//! Circuit breaker — port of powergate/server.py Circuits class.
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
}

pub struct Circuits {
    failures_threshold: u32,
    cooldown_s: f64,
    rows: Mutex<HashMap<String, CircuitRow>>,
}

impl Circuits {
    pub fn new(failures: u32, cooldown_s: f64) -> Self {
        Circuits {
            failures_threshold: failures,
            cooldown_s,
            rows: Mutex::new(HashMap::new()),
        }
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
            return ((row.open_until + self.cooldown_s - now + 0.999).ceil() as u32).max(1);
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
        });

        if row.open_until == 0.0 {
            return 0;
        }
        if now < row.open_until {
            return ((row.open_until - now + 0.999).ceil() as u32).max(1);
        }
        if row.probing {
            return ((row.open_until + self.cooldown_s - now + 0.999).ceil() as u32).max(1);
        }
        row.probing = true;
        row.probe_attempt = attempt;
        0
    }

    /// Record a health verdict.
    pub fn record(&self, channel: &str, ok: bool, attempt: Option<u64>, now: f64) {
        let mut rows = self.rows.lock().unwrap();
        let row = rows.entry(channel.to_string()).or_insert(CircuitRow {
            failures: 0,
            open_until: 0.0,
            probing: false,
            probe_attempt: None,
        });

        // Stale probe check
        if row.open_until != 0.0 && attempt.is_some() {
            if !row.probing || row.probe_attempt != attempt {
                return;
            }
        }

        if ok {
            row.failures = 0;
            row.open_until = 0.0;
            row.probing = false;
            row.probe_attempt = None;
            return;
        }

        if row.probing {
            row.open_until = now + self.cooldown_s;
            row.probing = false;
            row.probe_attempt = None;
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
            }
        }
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
}
