//! Circuit breaker for Powergate upstream channels.
//!
//! Per-channel upstream health: closed -> open -> half-open.
//! It can only refuse, never reroute.

use std::collections::HashMap;
use std::sync::Mutex;

#[derive(Clone, Debug)]
struct CircuitRow {
    failures: u32,
    open_until: f64,
    probing: bool,
    probe_attempt: Option<u64>,
    probe_deadline: f64,
    last_outcome: Option<String>,
    last_status: Option<u32>,
}

/// Default upper bound on how long a half-open probe may hold a channel before
/// the breaker allows a fresh probe, preventing a permanent deadlock even if a
/// caller fails to cancel a probe.
pub const DEFAULT_PROBE_TIMEOUT_S: f64 = 120.0;

pub struct Circuits {
    failures_threshold: u32,
    cooldown_s: f64,
    probe_timeout_s: f64,
    rows: Mutex<HashMap<String, CircuitRow>>,
}

impl Circuits {
    pub fn new(failures: u32, cooldown_s: f64) -> Self {
        Circuits {
            failures_threshold: failures,
            cooldown_s,
            probe_timeout_s: cooldown_s.max(DEFAULT_PROBE_TIMEOUT_S),
            rows: Mutex::new(HashMap::new()),
        }
    }

    pub fn with_probe_timeout(mut self, probe_timeout_s: f64) -> Self {
        self.probe_timeout_s = probe_timeout_s.max(1.0);
        self
    }

    /// Read-only check: seconds to wait without claiming a half-open probe.
    pub fn wait_seconds(&self, channel: &str, now: f64) -> u32 {
        let rows = self.rows.lock().unwrap();
        let row = match rows.get(channel) {
            Some(r) => r,
            None => return 0,
        };
        if row.open_until == 0.0 {
            return 0;
        }
        if now < row.open_until {
            return ((row.open_until - now + 0.999).ceil() as u32).max(1);
        }
        if row.probing {
            if now >= row.probe_deadline {
                return 0;
            }
            return ((row.probe_deadline - now).ceil() as u32).max(1);
        }
        0
    }

    /// Seconds to wait, or 0 when a request may run (one probe if half-open).
    pub fn blocked(&self, channel: &str, attempt: Option<u64>, now: f64) -> u32 {
        let mut rows = self.rows.lock().unwrap();
        let row = rows.entry(channel.to_string()).or_insert(CircuitRow {
            failures: 0,
            open_until: 0.0,
            probing: false,
            probe_attempt: None,
            probe_deadline: 0.0,
            last_outcome: None,
            last_status: None,
        });

        if row.open_until == 0.0 {
            return 0;
        }
        if now < row.open_until {
            return ((row.open_until - now + 0.999).ceil() as u32).max(1);
        }
        if row.probing {
            if now < row.probe_deadline {
                return ((row.probe_deadline - now).ceil() as u32).max(1);
            }
            row.probing = false;
            row.probe_attempt = None;
            row.probe_deadline = 0.0;
        }
        row.probing = true;
        row.probe_attempt = attempt;
        row.probe_deadline = now + self.probe_timeout_s;
        0
    }

    /// Record a health verdict.
    pub fn record(&self, channel: &str, ok: bool, attempt: Option<u64>, now: f64) {
        self.record_with(channel, ok, attempt, None, None, now)
    }

    /// Record a health verdict with the observed outcome/status for inventory.
    pub fn record_with(
        &self,
        channel: &str,
        ok: bool,
        attempt: Option<u64>,
        outcome: Option<&str>,
        status: Option<u32>,
        now: f64,
    ) {
        let mut rows = self.rows.lock().unwrap();
        let row = rows.entry(channel.to_string()).or_insert(CircuitRow {
            failures: 0,
            open_until: 0.0,
            probing: false,
            probe_attempt: None,
            probe_deadline: 0.0,
            last_outcome: None,
            last_status: None,
        });

        // Stale probe check
        if row.open_until != 0.0
            && attempt.is_some()
            && (!row.probing || row.probe_attempt != attempt)
        {
            return;
        }
        if let Some(outcome) = outcome {
            row.last_outcome = Some(outcome.to_string());
        }
        if let Some(status) = status {
            row.last_status = Some(status);
        }

        if ok {
            row.failures = 0;
            row.open_until = 0.0;
            row.probing = false;
            row.probe_attempt = None;
            row.probe_deadline = 0.0;
            return;
        }

        if row.probing {
            row.open_until = now + self.cooldown_s;
            row.probing = false;
            row.probe_attempt = None;
            row.probe_deadline = 0.0;
            row.failures = 0;
            return;
        }

        if row.open_until != 0.0 && now < row.open_until {
            return; // already open: one verdict per cooldown
        }

        row.failures += 1;
        if row.failures >= self.failures_threshold {
            row.open_until = now + self.cooldown_s;
            row.failures = 0;
        }
    }

    pub fn cancel_probe(&self, channel: &str, attempt: u64) {
        let mut rows = self.rows.lock().unwrap();
        if let Some(row) = rows.get_mut(channel) {
            if row.probing && row.probe_attempt == Some(attempt) {
                row.probing = false;
                row.probe_attempt = None;
                row.probe_deadline = 0.0;
            }
        }
    }

    /// Record a neutral loading response without hiding previous failures.
    pub fn record_loading(&self, channel: &str, attempt: Option<u64>) {
        let mut rows = self.rows.lock().unwrap();
        let row = rows.entry(channel.to_string()).or_insert(CircuitRow {
            failures: 0,
            open_until: 0.0,
            probing: false,
            probe_attempt: None,
            probe_deadline: 0.0,
            last_outcome: None,
            last_status: None,
        });
        if row.open_until != 0.0
            && (!row.probing || row.probe_attempt != attempt)
        {
            return;
        }
        row.last_outcome = Some("model_loading".into());
        row.last_status = Some(503);
        if row.probing {
            row.probing = false;
            row.probe_attempt = None;
            row.probe_deadline = 0.0;
        }
    }

    pub fn failures(&self, channel: &str) -> u32 {
        self.rows
            .lock()
            .unwrap()
            .get(channel)
            .map_or(0, |row| row.failures)
    }

    pub fn last_outcome(&self, channel: &str) -> Option<String> {
        self.rows
            .lock()
            .unwrap()
            .get(channel)
            .and_then(|row| row.last_outcome.clone())
    }

    pub fn last_status(&self, channel: &str) -> Option<u32> {
        self.rows
            .lock()
            .unwrap()
            .get(channel)
            .and_then(|row| row.last_status)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_initial_closed() {
        let c = Circuits::new(3, 30.0);
        assert_eq!(c.wait_seconds("ch1", 0.0), 0);
    }

    #[test]
    fn test_opens_after_failures() {
        let c = Circuits::new(3, 30.0);
        c.record("ch1", false, None, 0.0);
        c.record("ch1", false, None, 1.0);
        c.record("ch1", false, None, 2.0);
        assert!(c.wait_seconds("ch1", 2.5) > 0);
    }

    #[test]
    fn test_success_closes() {
        let c = Circuits::new(3, 30.0);
        c.record("ch1", false, None, 0.0);
        c.record("ch1", false, None, 1.0);
        c.record("ch1", false, None, 2.0);
        // Probe
        let _ = c.blocked("ch1", Some(1), 35.0);
        c.record("ch1", true, Some(1), 35.0);
        assert_eq!(c.wait_seconds("ch1", 35.0), 0);
    }

    #[test]
    fn test_cancel_probe() {
        let c = Circuits::new(3, 30.0);
        c.record("ch1", false, None, 0.0);
        c.record("ch1", false, None, 1.0);
        c.record("ch1", false, None, 2.0);
        let _ = c.blocked("ch1", Some(42), 35.0);
        c.cancel_probe("ch1", 42);
        // Should be able to probe again
        assert_eq!(c.blocked("ch1", Some(43), 35.0), 0);
    }

    #[test]
    fn test_stuck_probe_expires_at_deadline_and_stale_verdict_is_ignored() {
        let c = Circuits::new(2, 30.0).with_probe_timeout(20.0);
        c.record("ch1", false, None, 0.0);
        c.record("ch1", false, None, 1.0);
        assert!(c.wait_seconds("ch1", 10.0) > 0);
        // Claim half-open probe at t=35; deadline is t=55.
        assert_eq!(c.blocked("ch1", Some(10), 35.0), 0);
        // Second caller before deadline must wait.
        assert_eq!(c.wait_seconds("ch1", 45.0), 10);
        assert_eq!(c.blocked("ch1", Some(11), 45.0), 10);
        // Once probe deadline expires without cancel_probe, channel is no longer wedged.
        assert_eq!(c.wait_seconds("ch1", 55.0), 0);
        assert_eq!(c.blocked("ch1", Some(12), 55.0), 0);
        // Late verdict from abandoned probe 10 is ignored.
        c.record("ch1", false, Some(10), 56.0);
        assert_eq!(c.wait_seconds("ch1", 56.0), 19);
        // Active probe 12 closes the circuit cleanly.
        c.record("ch1", true, Some(12), 57.0);
        assert_eq!(c.wait_seconds("ch1", 57.0), 0);
    }
}
