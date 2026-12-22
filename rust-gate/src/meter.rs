//! Background energy budget and per-channel watt-hour ledger.
//!
//! Ports of `EnergyMeter` and `ChannelLedger` in `powergate/server.py`.
//! The ledger is display-only arithmetic: watts times seconds / 3600.

use chrono::{Datelike, Local, TimeZone};
use serde_json::{json, Value};
use std::collections::HashMap;
use std::sync::Mutex;

#[derive(Default)]
pub struct EnergyMeter {
    state: Mutex<MeterState>,
}

#[derive(Default)]
struct MeterState {
    day: Option<String>,
    used_wh: f64,
}

impl MeterState {
    fn roll(&mut self) {
        let today = Local::now().format("%Y-%m-%d").to_string();
        if self.day.as_deref() != Some(today.as_str()) {
            self.day = Some(today);
            self.used_wh = 0.0;
        }
    }
}

fn round4(value: f64) -> f64 {
    format!("{value:.4}").parse().unwrap_or(value)
}

impl EnergyMeter {
    pub fn snapshot(&self, budget_wh: f64) -> Option<Value> {
        if budget_wh <= 0.0 {
            return None;
        }
        let mut state = self.state.lock().unwrap();
        state.roll();
        Some(json!({
            "budget_wh": round4(budget_wh),
            "used_wh": round4(state.used_wh),
            "remaining_wh": round4(budget_wh - state.used_wh),
        }))
    }

    pub fn exhausted(&self, budget_wh: f64) -> bool {
        let mut state = self.state.lock().unwrap();
        state.roll();
        state.used_wh >= budget_wh
    }

    pub fn charge(&self, wh: f64) {
        if wh <= 0.0 {
            return;
        }
        let mut state = self.state.lock().unwrap();
        state.roll();
        state.used_wh += wh;
    }
}

/// Seconds to the next local midnight, clamped to at least one minute.
pub fn seconds_to_midnight() -> u32 {
    let now = Local::now();
    let tomorrow = match now.date_naive().succ_opt() {
        Some(day) => day,
        None => return 60,
    };
    let midnight =
        match Local.with_ymd_and_hms(tomorrow.year(), tomorrow.month(), tomorrow.day(), 0, 0, 0) {
            chrono::LocalResult::Single(value) => value,
            chrono::LocalResult::Ambiguous(value, _) => value,
            chrono::LocalResult::None => return 60,
        };
    let seconds = (midnight.timestamp() - now.timestamp()).max(60);
    seconds.min(u32::MAX as i64) as u32
}

#[derive(Default)]
pub struct ChannelLedger {
    rows: Mutex<HashMap<String, LedgerRow>>,
}

#[derive(Default, Clone)]
struct LedgerRow {
    wh: f64,
    seconds: f64,
    requests: u64,
}

impl ChannelLedger {
    pub fn charge(&self, channel: &str, draw_w: f64, seconds: f64) {
        if seconds <= 0.0 {
            return;
        }
        let mut rows = self.rows.lock().unwrap();
        let row = rows.entry(channel.to_string()).or_default();
        row.requests += 1;
        row.seconds += seconds;
        if draw_w > 0.0 {
            row.wh += draw_w * seconds / 3600.0;
        }
    }

    pub fn snapshot(&self) -> HashMap<String, Value> {
        let rows = self.rows.lock().unwrap();
        rows.iter()
            .map(|(name, row)| {
                (
                    name.clone(),
                    json!({
                        "wh": row.wh,
                        "seconds": row.seconds,
                        "requests": row.requests,
                    }),
                )
            })
            .collect()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn watt_hours_are_power_times_time() {
        let ledger = ChannelLedger::default();
        ledger.charge("text", 90.0, 40.0);
        let snapshot = ledger.snapshot();
        let row = &snapshot["text"];
        assert_eq!(row["wh"], 1.0);
        assert_eq!(row["seconds"], 40.0);
        assert_eq!(row["requests"], 1);
    }

    #[test]
    fn meter_reports_remaining_budget_and_resets_usage() {
        let meter = EnergyMeter::default();
        assert!(meter.snapshot(0.0).is_none());
        meter.charge(1.25);
        let snapshot = meter.snapshot(10.0).unwrap();
        assert_eq!(snapshot["used_wh"], 1.25);
        assert_eq!(snapshot["remaining_wh"], 8.75);
        assert!(meter.exhausted(1.0));
        assert!(!meter.exhausted(2.0));
    }

    #[test]
    fn seconds_to_midnight_is_at_least_one_minute() {
        assert!(seconds_to_midnight() >= 60);
    }
}
