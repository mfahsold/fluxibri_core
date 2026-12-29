//! Pure, zero-I/O, injected-clock parsers for all 4 upstream sources and `/energy` v2 merge.

use serde_json::{Map, Number, Value};
use std::collections::{BTreeMap, BTreeSet};

use crate::{DEFAULT_LOAD_W, EVCC_FUTURE_SKEW_S};

const EVCC_KEYS: &[&str] = &[
    "pvPower",
    "homePower",
    "batterySoc",
    "batteryPower",
    "tariffGrid",
    "tariffCo2",
];
const EVCC_TIME_KEYS: &[&str] = &["ts", "timestamp", "updated", "updated_at", "time"];

/// Normalized single-source reading before merging into `/energy` v2.
#[derive(Clone, Debug, PartialEq)]
pub struct Reading {
    pub pv_w: Option<f64>,
    pub load_w: Option<f64>,
    pub battery_soc: Option<f64>,
    pub battery_charge_w: Option<f64>,
    pub grid_renewable_pct: Option<f64>,
    pub grid_co2_g_kwh: Option<f64>,
    pub surplus_price_eur_kwh: Option<f64>,
    pub price_eur_kwh: Option<f64>,
    pub ts: i64,
}

impl Reading {
    pub fn empty(ts: i64) -> Self {
        Self {
            pv_w: None,
            load_w: None,
            battery_soc: None,
            battery_charge_w: None,
            grid_renewable_pct: None,
            grid_co2_g_kwh: None,
            surplus_price_eur_kwh: None,
            price_eur_kwh: None,
            ts,
        }
    }

    pub fn to_json(&self) -> Value {
        let mut map = Map::new();
        insert_opt_f64(&mut map, "pv_w", self.pv_w);
        insert_opt_f64(&mut map, "load_w", self.load_w);
        insert_opt_f64(&mut map, "battery_soc", self.battery_soc);
        insert_opt_f64(&mut map, "battery_charge_w", self.battery_charge_w);
        insert_opt_f64(&mut map, "grid_renewable_pct", self.grid_renewable_pct);
        insert_opt_f64(&mut map, "grid_co2_g_kwh", self.grid_co2_g_kwh);
        insert_opt_f64(&mut map, "surplus_price_eur_kwh", self.surplus_price_eur_kwh);
        insert_opt_f64(&mut map, "price_eur_kwh", self.price_eur_kwh);
        map.insert("ts".to_string(), Value::Number(Number::from(self.ts)));
        Value::Object(map)
    }
}

/// Merged Powergate `/energy` v2 JSON snapshot.
#[derive(Clone, Debug, PartialEq)]
pub struct EnergySnapshot {
    pub pv_w: f64,
    pub load_w: f64,
    pub battery_soc: f64,
    pub battery_charge_w: f64,
    pub grid_renewable_pct: Option<f64>,
    pub grid_co2_g_kwh: Option<f64>,
    pub surplus_price_eur_kwh: Option<f64>,
    pub price_eur_kwh: Option<f64>,
    pub ts: i64,
}

impl EnergySnapshot {
    pub fn to_json(&self) -> Value {
        let mut map = Map::new();
        insert_f64(&mut map, "pv_w", self.pv_w);
        insert_f64(&mut map, "load_w", self.load_w);
        insert_f64(&mut map, "battery_soc", self.battery_soc);
        insert_f64(&mut map, "battery_charge_w", self.battery_charge_w);
        insert_opt_f64(&mut map, "grid_renewable_pct", self.grid_renewable_pct);
        insert_opt_f64(&mut map, "grid_co2_g_kwh", self.grid_co2_g_kwh);
        insert_opt_f64(&mut map, "surplus_price_eur_kwh", self.surplus_price_eur_kwh);
        insert_opt_f64(&mut map, "price_eur_kwh", self.price_eur_kwh);
        map.insert("ts".to_string(), Value::Number(Number::from(self.ts)));
        Value::Object(map)
    }
}

fn insert_f64(map: &mut Map<String, Value>, key: &str, value: f64) {
    let normalized = if value == 0.0 { 0.0 } else { value };
    if let Some(num) = Number::from_f64(normalized) {
        map.insert(key.to_string(), Value::Number(num));
    }
}

fn insert_opt_f64(map: &mut Map<String, Value>, key: &str, value: Option<f64>) {
    if let Some(v) = value {
        insert_f64(map, key, v);
    }
}

/// Round to `decimals` decimal places using ties-to-even (matching Python `round()`).
pub fn round_ties_even_dp(value: f64, decimals: u32) -> f64 {
    let scale = 10_f64.powi(decimals as i32);
    let rounded = (value * scale).round_ties_even() / scale;
    if rounded == 0.0 {
        0.0
    } else {
        rounded
    }
}

/// Validate a finite `f64` already in Rust.
pub fn check_finite_f64(
    value: f64,
    name: &str,
    minimum: Option<f64>,
    maximum: Option<f64>,
) -> Result<f64, String> {
    if !value.is_finite() {
        return Err(format!("{name}: expected a finite number"));
    }
    if let Some(min) = minimum {
        if value < min {
            return Err(format!("{name}: must be >= {min}, got {value}"));
        }
    }
    if let Some(max) = maximum {
        if value > max {
            return Err(format!("{name}: must be <= {max}, got {value}"));
        }
    }
    Ok(if value == 0.0 { 0.0 } else { value })
}

/// Parse a JSON value into a finite float, rejecting booleans, null, NaN, inf, and out-of-range values.
pub fn finite_float(
    raw: &Value,
    name: &str,
    minimum: Option<f64>,
    maximum: Option<f64>,
) -> Result<f64, String> {
    let value = match raw {
        Value::Number(n) => n
            .as_f64()
            .ok_or_else(|| format!("{name}: expected a finite number"))?,
        Value::String(s) => {
            let trimmed = s.trim();
            if trimmed.is_empty() {
                return Err(format!("{name}: expected a finite number"));
            }
            trimmed
                .parse::<f64>()
                .map_err(|_| format!("{name}: expected a finite number"))?
        }
        Value::Bool(_) | Value::Null | Value::Array(_) | Value::Object(_) => {
            return Err(format!("{name}: expected a finite number"));
        }
    };
    check_finite_f64(value, name, minimum, maximum)
}

fn validate_clock_bounds(now_s: f64, max_age_s: f64) -> Result<(f64, f64), String> {
    let now = check_finite_f64(now_s, "now_s", Some(0.0), None)?;
    let max_age = check_finite_f64(max_age_s, "max_age_s", Some(0.0), None)?;
    Ok((now, max_age))
}

fn is_leap_year(year: i64) -> bool {
    (year % 4 == 0 && year % 100 != 0) || (year % 400 == 0)
}

fn days_in_month(year: i64, month: u32) -> u32 {
    match month {
        1 | 3 | 5 | 7 | 8 | 10 | 12 => 31,
        4 | 6 | 9 | 11 => 30,
        2 => {
            if is_leap_year(year) {
                29
            } else {
                28
            }
        }
        _ => 0,
    }
}

/// Howard Hinnant's civil-date to days-since-1970-01-01 conversion.
fn days_from_civil(year: i64, month: u32, day: u32) -> i64 {
    let y = if month <= 2 { year - 1 } else { year };
    let era = if y >= 0 { y } else { y - 399 } / 400;
    let yoe = (y - era * 400) as u64;
    let m = month as u64;
    let d = day as u64;
    let doy = (153 * (if m > 2 { m - 3 } else { m + 9 }) + 2) / 5 + d - 1;
    let doe = yoe * 365 + yoe / 4 - yoe / 100 + doy;
    era * 146_097 + (doe as i64) - 719_468
}

fn parse_ascii_u32(bytes: &[u8]) -> Option<u32> {
    if bytes.is_empty() || !bytes.iter().all(|b| b.is_ascii_digit()) {
        return None;
    }
    let mut acc: u32 = 0;
    for &b in bytes {
        acc = acc.checked_mul(10)?.checked_add((b - b'0') as u32)?;
    }
    Some(acc)
}

/// Parse ISO-8601 date/datetime strings (UTC default for naive timestamps, `Z`, `+HH:MM`, `-HH:MM`,
/// optional fractional seconds) into epoch seconds.
fn parse_iso8601_s(text: &str) -> Result<f64, String> {
    let b = text.as_bytes();
    if b.len() < 10 || b[4] != b'-' || b[7] != b'-' {
        return Err("invalid ISO-8601 timestamp".to_string());
    }
    let year = parse_ascii_u32(&b[0..4]).ok_or("invalid year")? as i64;
    let month = parse_ascii_u32(&b[5..7]).ok_or("invalid month")?;
    let day = parse_ascii_u32(&b[8..10]).ok_or("invalid day")?;
    if !(1..=12).contains(&month) || day < 1 || day > days_in_month(year, month) {
        return Err("invalid calendar date".to_string());
    }

    let mut hour: u32 = 0;
    let mut minute: u32 = 0;
    let mut second: u32 = 0;
    let mut frac_s: f64 = 0.0;
    let mut tz_offset_s: i64 = 0;

    if b.len() > 10 {
        let sep = b[10];
        if sep != b'T' && sep != b't' && sep != b' ' {
            return Err("invalid ISO-8601 separator".to_string());
        }
        let rest = &b[11..];
        if rest.len() < 5 || rest[2] != b':' {
            return Err("invalid ISO-8601 time".to_string());
        }
        hour = parse_ascii_u32(&rest[0..2]).ok_or("invalid hour")?;
        minute = parse_ascii_u32(&rest[3..5]).ok_or("invalid minute")?;
        if hour > 23 || minute > 59 {
            return Err("invalid hour or minute".to_string());
        }
        let mut pos = 5;
        if pos < rest.len() && rest[pos] == b':' {
            if rest.len() < pos + 3 {
                return Err("invalid second".to_string());
            }
            second = parse_ascii_u32(&rest[pos + 1..pos + 3]).ok_or("invalid second")?;
            if second > 59 {
                return Err("invalid second".to_string());
            }
            pos += 3;
            if pos < rest.len() && (rest[pos] == b'.' || rest[pos] == b',') {
                pos += 1;
                let frac_start = pos;
                while pos < rest.len() && rest[pos].is_ascii_digit() {
                    pos += 1;
                }
                if pos == frac_start {
                    return Err("empty fractional seconds".to_string());
                }
                let frac_str = std::str::from_utf8(&rest[frac_start..pos])
                    .map_err(|_| "invalid fractional seconds")?;
                let mut denom = 1.0_f64;
                let mut num = 0.0_f64;
                for ch in frac_str.bytes().take(9) {
                    num = num * 10.0 + ((ch - b'0') as f64);
                    denom *= 10.0;
                }
                frac_s = num / denom;
            }
        }
        if pos < rest.len() {
            let tz = &rest[pos..];
            if tz == b"Z" || tz == b"z" {
                tz_offset_s = 0;
            } else if tz[0] == b'+' || tz[0] == b'-' {
                let sign: i64 = if tz[0] == b'+' { 1 } else { -1 };
                let digits = &tz[1..];
                let (tz_h, tz_m, tz_s) = if digits.len() == 5 && digits[2] == b':' {
                    (
                        parse_ascii_u32(&digits[0..2]).ok_or("invalid tz hour")?,
                        parse_ascii_u32(&digits[3..5]).ok_or("invalid tz minute")?,
                        0u32,
                    )
                } else if digits.len() == 8 && digits[2] == b':' && digits[5] == b':' {
                    (
                        parse_ascii_u32(&digits[0..2]).ok_or("invalid tz hour")?,
                        parse_ascii_u32(&digits[3..5]).ok_or("invalid tz minute")?,
                        parse_ascii_u32(&digits[6..8]).ok_or("invalid tz second")?,
                    )
                } else if digits.len() == 4 {
                    (
                        parse_ascii_u32(&digits[0..2]).ok_or("invalid tz hour")?,
                        parse_ascii_u32(&digits[2..4]).ok_or("invalid tz minute")?,
                        0u32,
                    )
                } else if digits.len() == 2 {
                    (
                        parse_ascii_u32(&digits[0..2]).ok_or("invalid tz hour")?,
                        0u32,
                        0u32,
                    )
                } else {
                    return Err("invalid ISO-8601 timezone offset".to_string());
                };
                if tz_h > 23 || tz_m > 59 || tz_s > 59 {
                    return Err("invalid ISO-8601 timezone offset range".to_string());
                }
                tz_offset_s = sign * ((tz_h as i64) * 3600 + (tz_m as i64) * 60 + (tz_s as i64));
            } else {
                return Err("unexpected trailing characters in ISO-8601 timestamp".to_string());
            }
        }
    }

    let days = days_from_civil(year, month, day);
    let whole_s = days * 86_400
        + (hour as i64) * 3_600
        + (minute as i64) * 60
        + (second as i64)
        - tz_offset_s;
    let epoch = (whole_s as f64) + frac_s;
    if !epoch.is_finite() || epoch < 0.0 {
        return Err("timestamp out of range".to_string());
    }
    Ok(epoch)
}

/// Parse epoch seconds, epoch milliseconds (`> 1e11`), or ISO-8601 into epoch seconds.
pub fn parse_timestamp_s(raw: &Value, name: &str) -> Result<f64, String> {
    match raw {
        Value::Bool(_) | Value::Null | Value::Array(_) | Value::Object(_) => {
            Err(format!("{name}: expected a timestamp"))
        }
        Value::String(s) => {
            let text = s.trim();
            if text.is_empty() {
                return Err(format!("{name}: empty timestamp"));
            }
            if let Ok(numeric) = finite_float(raw, name, Some(0.0), None) {
                return Ok(if numeric > 1e11 {
                    numeric / 1000.0
                } else {
                    numeric
                });
            }
            parse_iso8601_s(text).map_err(|_| format!("{name}: invalid ISO-8601 timestamp"))
        }
        Value::Number(_) => {
            let numeric = finite_float(raw, name, Some(0.0), None)?;
            Ok(if numeric > 1e11 {
                numeric / 1000.0
            } else {
                numeric
            })
        }
    }
}

fn ts_to_i64(ts: f64, name: &str) -> Result<i64, String> {
    if !ts.is_finite() || ts < 0.0 || ts > (i64::MAX as f64) {
        return Err(format!("{name}: timestamp out of range"));
    }
    Ok(ts.trunc() as i64)
}

// ---------------------------------------------------------------------------
// 1. Fraunhofer Energy-Charts
// ---------------------------------------------------------------------------

/// Parse Fraunhofer Energy-Charts `/ren_share_forecast` or `/signal` JSON.
pub fn parse_energy_charts(
    payload: &Value,
    now_s: f64,
    max_age_s: f64,
) -> Result<Reading, String> {
    let (now, max_age) = validate_clock_bounds(now_s, max_age_s)?;
    let obj = payload
        .as_object()
        .ok_or_else(|| "energy-charts: expected a JSON object".to_string())?;
    let raw_times = obj
        .get("unix_seconds")
        .and_then(Value::as_array)
        .filter(|arr| !arr.is_empty())
        .ok_or_else(|| "energy-charts: missing or empty unix_seconds list".to_string())?;

    let share_key = ["ren_share", "share"]
        .into_iter()
        .find(|key| obj.get(*key).is_some_and(|v| !v.is_null()))
        .ok_or_else(|| "energy-charts: missing ren_share or share list".to_string())?;
    let raw_shares = obj
        .get(share_key)
        .and_then(Value::as_array)
        .filter(|arr| arr.len() == raw_times.len())
        .ok_or_else(|| format!("energy-charts: {share_key} length must match unix_seconds"))?;

    let mut past_samples: Vec<(f64, &Value)> = Vec::new();
    for (raw_ts, raw_val) in raw_times.iter().zip(raw_shares.iter()) {
        let ts = parse_timestamp_s(raw_ts, "unix_seconds")?;
        if ts <= now {
            past_samples.push((ts, raw_val));
        }
    }
    if past_samples.is_empty() {
        return Err("energy-charts: no sample at or before now_s".to_string());
    }

    // Stable descending sort on timestamp; inspect newest candidate first so corrupt
    // latest readings never fall back to an older slot.
    past_samples.sort_by(|a, b| b.0.total_cmp(&a.0));
    for (ts, raw_val) in past_samples {
        if raw_val.is_null() {
            continue;
        }
        let share = finite_float(raw_val, share_key, Some(0.0), Some(100.0))?;
        if now - ts > max_age {
            return Err(format!(
                "energy-charts: latest sample is {:.0}s old (max {max_age}s)",
                now - ts
            ));
        }
        let mut reading = Reading::empty(ts_to_i64(ts, "unix_seconds")?);
        reading.grid_renewable_pct = Some(share);
        return Ok(reading);
    }

    Err("energy-charts: no non-null sample at or before now_s".to_string())
}

// ---------------------------------------------------------------------------
// 2. aWATTar
// ---------------------------------------------------------------------------

/// Parse aWATTar `/v1/marketdata` JSON and return `(reading, interval_end_s)`.
pub fn parse_awattar_with_expiry(
    payload: &Value,
    now_s: f64,
    max_age_s: f64,
) -> Result<(Reading, f64), String> {
    let (now, _max_age) = validate_clock_bounds(now_s, max_age_s)?;
    let obj = payload
        .as_object()
        .ok_or_else(|| "awattar: expected a JSON object".to_string())?;
    let items = obj
        .get("data")
        .and_then(Value::as_array)
        .filter(|arr| !arr.is_empty())
        .ok_or_else(|| "awattar: missing or empty data list".to_string())?;

    let mut matched: Option<(f64, f64)> = None;
    for entry in items {
        let map = entry
            .as_object()
            .ok_or_else(|| "awattar: each data entry must be an object".to_string())?;
        let start_s = parse_timestamp_s(
            map.get("start_timestamp").unwrap_or(&Value::Null),
            "start_timestamp",
        )?;
        let end_s = parse_timestamp_s(
            map.get("end_timestamp").unwrap_or(&Value::Null),
            "end_timestamp",
        )?;
        if end_s <= start_s {
            return Err("awattar: end_timestamp must exceed start_timestamp".to_string());
        }
        if let Some(unit) = map.get("unit") {
            if !unit.is_null() {
                let u = unit
                    .as_str()
                    .ok_or_else(|| format!("awattar: unsupported unit {unit} (expected Eur/MWh)"))?;
                if !u.trim().eq_ignore_ascii_case("eur/mwh") {
                    return Err(format!(
                        "awattar: unsupported unit '{u}' (expected Eur/MWh)"
                    ));
                }
            }
        }
        let price_mwh = finite_float(
            map.get("marketprice").unwrap_or(&Value::Null),
            "marketprice",
            None,
            None,
        )?;
        if start_s <= now && now < end_s {
            let price_kwh = round_ties_even_dp(price_mwh / 1000.0, 6);
            if let Some((prev_price, _)) = matched {
                if prev_price != price_kwh {
                    return Err("awattar: conflicting active intervals for now_s".to_string());
                }
            }
            matched = Some((price_kwh, end_s));
        }
    }

    let (price_kwh, end_s) =
        matched.ok_or_else(|| "awattar: no active interval covers now_s".to_string())?;
    let mut reading = Reading::empty(ts_to_i64(now, "now_s")?);
    reading.surplus_price_eur_kwh = Some(price_kwh);
    Ok((reading, end_s))
}

/// Parse aWATTar `/v1/marketdata` JSON into `surplus_price_eur_kwh` + `ts`.
pub fn parse_awattar(payload: &Value, now_s: f64, max_age_s: f64) -> Result<Reading, String> {
    let (reading, _end_s) = parse_awattar_with_expiry(payload, now_s, max_age_s)?;
    Ok(reading)
}

// ---------------------------------------------------------------------------
// 3. Local evcc
// ---------------------------------------------------------------------------

/// Parse local `evcc` `/api/state` JSON (including legacy `result` wrapper).
pub fn parse_evcc(payload: &Value, now_s: f64, max_age_s: f64) -> Result<Reading, String> {
    let (now, max_age) = validate_clock_bounds(now_s, max_age_s)?;
    let top = payload
        .as_object()
        .ok_or_else(|| "evcc: expected a JSON object".to_string())?;

    let state = if !EVCC_KEYS.iter().any(|key| top.contains_key(*key)) {
        top.get("result").and_then(Value::as_object).unwrap_or(top)
    } else {
        top
    };

    let mut reading = Reading::empty(0);
    let mut any_field = false;

    if let Some(v) = state.get("pvPower").filter(|v| !v.is_null()) {
        reading.pv_w = Some(finite_float(v, "pvPower", Some(0.0), None)?);
        any_field = true;
    }
    if let Some(v) = state.get("homePower").filter(|v| !v.is_null()) {
        reading.load_w = Some(finite_float(v, "homePower", Some(0.0), None)?);
        any_field = true;
    }
    if let Some(v) = state.get("batterySoc").filter(|v| !v.is_null()) {
        reading.battery_soc = Some(finite_float(v, "batterySoc", Some(0.0), Some(100.0))?);
        any_field = true;
    }
    if let Some(v) = state.get("batteryPower").filter(|v| !v.is_null()) {
        let bat_w = finite_float(v, "batteryPower", None, None)?;
        reading.battery_charge_w = Some(if bat_w >= 0.0 { 0.0 } else { -bat_w });
        any_field = true;
    }
    if let Some(v) = state.get("tariffGrid").filter(|v| !v.is_null()) {
        reading.price_eur_kwh = Some(finite_float(v, "tariffGrid", None, None)?);
        any_field = true;
    }
    if let Some(v) = state.get("tariffCo2").filter(|v| !v.is_null()) {
        reading.grid_co2_g_kwh = Some(finite_float(v, "tariffCo2", Some(0.0), None)?);
        any_field = true;
    }

    if !any_field {
        return Err("evcc: payload contains no supported measurements".to_string());
    }

    let mut source_ts: Option<f64> = None;
    for key in EVCC_TIME_KEYS {
        let raw_ts = if state.contains_key(*key) {
            state.get(*key)
        } else {
            top.get(*key)
        };
        if let Some(v) = raw_ts.filter(|v| !v.is_null()) {
            source_ts = Some(parse_timestamp_s(v, key)?);
            break;
        }
    }

    if let Some(sts) = source_ts {
        if sts - now > EVCC_FUTURE_SKEW_S {
            return Err("evcc: timestamp is in the future".to_string());
        }
        if now - sts > max_age {
            return Err(format!(
                "evcc: sample is {:.0}s old (max {max_age}s)",
                now - sts
            ));
        }
        reading.ts = ts_to_i64(sts, "evcc.ts")?;
    } else {
        reading.ts = ts_to_i64(now, "now_s")?;
    }

    Ok(reading)
}

// ---------------------------------------------------------------------------
// 4. Bundesnetzagentur SMARD (renewable share + day-ahead wholesale price)
// ---------------------------------------------------------------------------

/// Strictly ordered wrapper for non-negative finite `f64` timestamps (`-0.0` normalized to `+0.0`).
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
struct NonNegTs(u64);

impl NonNegTs {
    fn new(v: f64) -> Self {
        let norm = if v == 0.0 { 0.0 } else { v };
        debug_assert!(norm.is_finite() && norm >= 0.0);
        Self(norm.to_bits())
    }

    fn value(self) -> f64 {
        f64::from_bits(self.0)
    }
}

fn json_values_match_python_eq(a: &Value, b: &Value) -> bool {
    match (a, b) {
        (Value::Number(na), Value::Number(nb)) => na.as_f64() == nb.as_f64(),
        _ => a == b,
    }
}

fn extract_smard_past_series<'a>(
    payload: &'a Value,
    now: f64,
    name: &str,
) -> Result<BTreeMap<NonNegTs, &'a Value>, String> {
    let obj = payload
        .as_object()
        .ok_or_else(|| format!("{name}: expected a JSON object"))?;
    let series = obj
        .get("series")
        .and_then(Value::as_array)
        .filter(|arr| !arr.is_empty())
        .ok_or_else(|| format!("{name}: missing or empty series list"))?;

    let mut past: BTreeMap<NonNegTs, &'a Value> = BTreeMap::new();
    for (idx, entry) in series.iter().enumerate() {
        let pair = entry
            .as_array()
            .filter(|arr| arr.len() == 2)
            .ok_or_else(|| format!("{name}: series[{idx}] must be a [timestamp, value] pair"))?;
        let ts = parse_timestamp_s(&pair[0], &format!("{name}.series[{idx}].ts"))?;
        if ts > now {
            continue;
        }
        let val = &pair[1];
        let key = NonNegTs::new(ts);
        if let Some(prev) = past.get(&key) {
            if !json_values_match_python_eq(prev, val) {
                return Err(format!("{name}: conflicting duplicate timestamp {ts}"));
            }
        }
        past.insert(key, val);
    }
    Ok(past)
}

/// Parse two SMARD `series` payloads into `grid_renewable_pct` + `ts`.
pub fn parse_smard_renewable_share(
    ren_payload: &Value,
    total_payload: &Value,
    now_s: f64,
    max_age_s: f64,
) -> Result<Reading, String> {
    let (now, max_age) = validate_clock_bounds(now_s, max_age_s)?;
    let ren_past = extract_smard_past_series(ren_payload, now, "smard-renewable")?;
    let total_past = extract_smard_past_series(total_payload, now, "smard-total")?;
    if ren_past.is_empty() || total_past.is_empty() {
        return Err("smard-renewable: no sample at or before now_s".to_string());
    }

    let mut all_ts: BTreeSet<NonNegTs> = BTreeSet::new();
    all_ts.extend(ren_past.keys().copied());
    all_ts.extend(total_past.keys().copied());

    for ts_key in all_ts.into_iter().rev() {
        let ts = ts_key.value();
        let raw_ren = ren_past.get(&ts_key).copied();
        let raw_total = total_past.get(&ts_key).copied();

        // Validate non-null values at newer buckets first so corrupt values are
        // never masked by a trailing null on the peer series.
        let mut ren_val: Option<f64> = None;
        if let Some(v) = raw_ren.filter(|v| !v.is_null()) {
            ren_val = Some(finite_float(v, "smard-renewable.value", Some(0.0), None)?);
        }
        let mut total_val: Option<f64> = None;
        if let Some(v) = raw_total.filter(|v| !v.is_null()) {
            let tv = finite_float(v, "smard-total.value", None, None)?;
            if tv <= 0.0 {
                return Err(format!("smard-total.value: must be > 0, got {tv}"));
            }
            total_val = Some(tv);
        }

        let (Some(rv), Some(tv)) = (ren_val, total_val) else {
            continue;
        };

        if now - ts > max_age {
            return Err(format!(
                "smard-renewable: latest aligned sample is {:.0}s old (max {max_age}s)",
                now - ts
            ));
        }

        let clamped = ((rv / tv) * 100.0).min(100.0);
        let pct = round_ties_even_dp(clamped, 2);
        let mut reading = Reading::empty(ts_to_i64(ts, "smard-renewable.ts")?);
        reading.grid_renewable_pct = Some(pct);
        return Ok(reading);
    }

    Err("smard-renewable: no aligned non-null sample at or before now_s".to_string())
}

/// Parse a SMARD day-ahead wholesale price `series` (EUR/MWh) into EUR/kWh.
pub fn parse_smard_price(
    payload: &Value,
    now_s: f64,
    max_age_s: f64,
) -> Result<Reading, String> {
    let (now, max_age) = validate_clock_bounds(now_s, max_age_s)?;
    let past = extract_smard_past_series(payload, now, "smard-price")?;
    if past.is_empty() {
        return Err("smard-price: no sample at or before now_s".to_string());
    }

    for (ts_key, raw_val) in past.into_iter().rev() {
        if raw_val.is_null() {
            continue;
        }
        let ts = ts_key.value();
        let price_mwh = finite_float(raw_val, "smard-price.value", None, None)?;
        if now - ts > max_age {
            return Err(format!(
                "smard-price: latest sample is {:.0}s old (max {max_age}s)",
                now - ts
            ));
        }
        let price_kwh = round_ties_even_dp(price_mwh / 1000.0, 6);
        let mut reading = Reading::empty(ts_to_i64(ts, "smard-price.ts")?);
        reading.surplus_price_eur_kwh = Some(price_kwh);
        return Ok(reading);
    }

    Err("smard-price: no non-null sample at or before now_s".to_string())
}

// ---------------------------------------------------------------------------
// Hybrid & Grid-Only Merge
// ---------------------------------------------------------------------------

/// Combine one or more validated readings into one `/energy` v2 snapshot.
/// Earlier readings take precedence when multiple sources report the same key.
pub fn merge_readings(
    readings: &[Reading],
    default_load_w: f64,
) -> Result<EnergySnapshot, String> {
    let load_default = check_finite_f64(default_load_w, "default_load_w", Some(0.0), None)?;
    if readings.is_empty() {
        return Err("no readings to merge".to_string());
    }

    let mut pv_w: Option<f64> = None;
    let mut load_w: Option<f64> = None;
    let mut battery_soc: Option<f64> = None;
    let mut battery_charge_w: Option<f64> = None;
    let mut grid_renewable_pct: Option<f64> = None;
    let mut grid_co2_g_kwh: Option<f64> = None;
    let mut surplus_price_eur_kwh: Option<f64> = None;
    let mut price_eur_kwh: Option<f64> = None;
    let mut max_ts = i64::MIN;

    for reading in readings {
        if reading.ts < 0 {
            return Err("ts: must be >= 0".to_string());
        }
        if reading.ts > max_ts {
            max_ts = reading.ts;
        }
        if let Some(v) = reading.pv_w {
            let valid = check_finite_f64(v, "pv_w", Some(0.0), None)?;
            if pv_w.is_none() {
                pv_w = Some(valid);
            }
        }
        if let Some(v) = reading.load_w {
            let valid = check_finite_f64(v, "load_w", Some(0.0), None)?;
            if load_w.is_none() {
                load_w = Some(valid);
            }
        }
        if let Some(v) = reading.battery_soc {
            let valid = check_finite_f64(v, "battery_soc", Some(0.0), Some(100.0))?;
            if battery_soc.is_none() {
                battery_soc = Some(valid);
            }
        }
        if let Some(v) = reading.battery_charge_w {
            let valid = check_finite_f64(v, "battery_charge_w", Some(0.0), None)?;
            if battery_charge_w.is_none() {
                battery_charge_w = Some(valid);
            }
        }
        if let Some(v) = reading.grid_renewable_pct {
            let valid = check_finite_f64(v, "grid_renewable_pct", Some(0.0), Some(100.0))?;
            if grid_renewable_pct.is_none() {
                grid_renewable_pct = Some(valid);
            }
        }
        if let Some(v) = reading.grid_co2_g_kwh {
            let valid = check_finite_f64(v, "grid_co2_g_kwh", Some(0.0), None)?;
            if grid_co2_g_kwh.is_none() {
                grid_co2_g_kwh = Some(valid);
            }
        }
        if let Some(v) = reading.surplus_price_eur_kwh {
            let valid = check_finite_f64(v, "surplus_price_eur_kwh", None, None)?;
            if surplus_price_eur_kwh.is_none() {
                surplus_price_eur_kwh = Some(valid);
            }
        }
        if let Some(v) = reading.price_eur_kwh {
            let valid = check_finite_f64(v, "price_eur_kwh", None, None)?;
            if price_eur_kwh.is_none() {
                price_eur_kwh = Some(valid);
            }
        }
    }

    let final_pv = pv_w.unwrap_or(0.0);
    let final_load = load_w.unwrap_or(load_default);
    let final_soc = battery_soc.unwrap_or(0.0);
    let final_charge = battery_charge_w.unwrap_or(0.0);

    if !(final_pv - final_load - final_charge).is_finite() {
        return Err("merged measurements do not yield a finite surplus".to_string());
    }

    Ok(EnergySnapshot {
        pv_w: final_pv,
        load_w: final_load,
        battery_soc: final_soc,
        battery_charge_w: final_charge,
        grid_renewable_pct,
        grid_co2_g_kwh,
        surplus_price_eur_kwh,
        price_eur_kwh,
        ts: max_ts,
    })
}

/// Merge helper with default grid-only fallback load (`DEFAULT_LOAD_W = 120.0`).
pub fn merge_readings_default(readings: &[Reading]) -> Result<EnergySnapshot, String> {
    merge_readings(readings, DEFAULT_LOAD_W)
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    const NOW: f64 = 1_767_000_000.0; // 2025-12-29T09:20:00Z

    #[test]
    fn energy_charts_valid_signal_and_failure_cases() {
        let payload = json!({
            "unix_seconds": [NOW - 1800.0, NOW - 900.0, NOW, NOW + 900.0],
            "ren_share": [71.2, 78.5, 82.4, 91.0]
        });
        let r = parse_energy_charts(&payload, NOW, 900.0).unwrap();
        assert_eq!(r.grid_renewable_pct, Some(82.4));
        assert_eq!(r.ts, NOW as i64);

        let signal = json!({
            "unix_seconds": [NOW - 600.0, NOW],
            "share": [64.5, null]
        });
        let r2 = parse_energy_charts(&signal, NOW, 900.0).unwrap();
        assert_eq!(r2.grid_renewable_pct, Some(64.5));
        assert_eq!(r2.ts, (NOW - 600.0) as i64);

        // Reject out-of-range, bool, string, stale, future-only, mismatched, empty.
        for bad in [
            json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, -0.1]}),
            json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, 100.1]}),
            json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, true]}),
            json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, "nan"]}),
            json!({"unix_seconds": [NOW - 1200.0], "ren_share": [80.0]}),
            json!({"unix_seconds": [NOW + 300.0], "ren_share": [80.0]}),
            json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0]}),
            json!({}),
            json!([]),
            json!({"unix_seconds": [NOW], "ren_share": [null]}),
        ] {
            assert!(
                parse_energy_charts(&bad, NOW, 900.0).is_err(),
                "expected error for {bad}"
            );
        }
    }

    #[test]
    fn awattar_active_interval_negative_price_and_rejections() {
        let payload = json!({
            "object": "list",
            "data": [
                {
                    "start_timestamp": ((NOW - 3600.0) * 1000.0) as i64,
                    "end_timestamp": (NOW * 1000.0) as i64,
                    "marketprice": 42.0,
                    "unit": "Eur/MWh"
                },
                {
                    "start_timestamp": (NOW * 1000.0) as i64,
                    "end_timestamp": ((NOW + 3600.0) * 1000.0) as i64,
                    "marketprice": -12.0,
                    "unit": "Eur/MWh"
                }
            ]
        });
        let (r, end_s) = parse_awattar_with_expiry(&payload, NOW, 900.0).unwrap();
        assert_eq!(r.surplus_price_eur_kwh, Some(-0.012));
        assert_eq!(r.ts, NOW as i64);
        assert_eq!(end_s, NOW + 3600.0);

        // Negative zero normalizes to +0.0.
        let z = json!({
            "data": [{"start_timestamp": NOW - 60.0, "end_timestamp": NOW + 3540.0, "marketprice": -0.0}]
        });
        let rz = parse_awattar(&z, NOW, 900.0).unwrap();
        assert_eq!(rz.surplus_price_eur_kwh.unwrap().to_bits(), 0.0_f64.to_bits());

        // Reject expired half-open, future, bad unit, inverted bounds, bool, NaN string.
        for bad in [
            json!({"data": [{"start_timestamp": ((NOW - 7200.0) * 1000.0) as i64, "end_timestamp": (NOW * 1000.0) as i64, "marketprice": 15.0}]}),
            json!({"data": [{"start_timestamp": ((NOW + 1.0) * 1000.0) as i64, "end_timestamp": ((NOW + 3600.0) * 1000.0) as i64, "marketprice": 15.0}]}),
            json!({"data": [{"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": 10.0, "unit": "ct/kWh"}]}),
            json!({"data": [{"start_timestamp": NOW + 10.0, "end_timestamp": NOW - 10.0, "marketprice": 10.0}]}),
            json!({"data": [{"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": true}]}),
            json!({"data": [{"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": "NaN"}]}),
            json!({}),
            json!({"data": []}),
        ] {
            assert!(
                parse_awattar(&bad, NOW, 900.0).is_err(),
                "expected error for {bad}"
            );
        }
    }

    #[test]
    fn evcc_charging_discharging_result_wrapper_and_iso_timestamps() {
        let charging = json!({
            "pvPower": 640.0,
            "homePower": 180.0,
            "batterySoc": 72.5,
            "batteryPower": -210.0,
            "tariffGrid": 0.18,
            "tariffCo2": 95.0
        });
        let r = parse_evcc(&charging, NOW, 900.0).unwrap();
        assert_eq!(r.pv_w, Some(640.0));
        assert_eq!(r.load_w, Some(180.0));
        assert_eq!(r.battery_soc, Some(72.5));
        assert_eq!(r.battery_charge_w, Some(210.0));
        assert_eq!(r.price_eur_kwh, Some(0.18));
        assert_eq!(r.grid_co2_g_kwh, Some(95.0));
        assert_eq!(r.ts, NOW as i64);

        let wrapped = json!({
            "result": {
                "pvPower": 0.0,
                "homePower": 240.0,
                "batterySoc": 40.0,
                "batteryPower": 190.0,
                "tariffCo2": null,
                "updated": "2025-12-29T09:20:00Z"
            }
        });
        let r2 = parse_evcc(&wrapped, NOW, 900.0).unwrap();
        assert_eq!(r2.battery_charge_w, Some(0.0));
        assert_eq!(r2.grid_co2_g_kwh, None);
        assert_eq!(r2.ts, NOW as i64);

        // Positive timezone offset matching NOW (2025-12-29T10:20:00+01:00 == 09:20:00Z).
        let tz_wrapped = json!({
            "pvPower": 100.0,
            "updated_at": "2025-12-29T10:20:00+01:00"
        });
        assert_eq!(parse_evcc(&tz_wrapped, NOW, 900.0).unwrap().ts, NOW as i64);

        // Reject empty, out-of-range, stale, future skew > 5s.
        for bad in [
            json!({}),
            json!({"result": {}}),
            json!({"pvPower": -1.0}),
            json!({"homePower": "nan"}),
            json!({"batterySoc": 101.0}),
            json!({"tariffCo2": -5.0}),
            json!({"pvPower": 100.0, "ts": NOW - 1000.0}),
            json!({"pvPower": 100.0, "ts": NOW + 60.0}),
        ] {
            assert!(
                parse_evcc(&bad, NOW, 900.0).is_err(),
                "expected error for {bad}"
            );
        }
    }

    #[test]
    fn smard_renewable_share_and_price_edge_cases() {
        let ren = json!({
            "series": [
                [((NOW - 1800.0) * 1000.0) as i64, 2800.0],
                [((NOW - 900.0) * 1000.0) as i64, 3296.0],
                [(NOW * 1000.0) as i64, null],
                [((NOW + 900.0) * 1000.0) as i64, null]
            ]
        });
        let total = json!({
            "series": [
                [((NOW - 1800.0) * 1000.0) as i64, 4000.0],
                [((NOW - 900.0) * 1000.0) as i64, 4000.0],
                [(NOW * 1000.0) as i64, null],
                [((NOW + 900.0) * 1000.0) as i64, null]
            ]
        });
        let r = parse_smard_renewable_share(&ren, &total, NOW, 900.0).unwrap();
        assert_eq!(r.grid_renewable_pct, Some(82.4));
        assert_eq!(r.ts, (NOW - 900.0) as i64);

        // Net export clamps at 100.0% and skips asymmetric trailing null.
        let r_clamp = parse_smard_renewable_share(
            &json!({"series": [[((NOW - 900.0) * 1000.0) as i64, 5200.0], [(NOW * 1000.0) as i64, 5300.0]]}),
            &json!({"series": [[((NOW - 900.0) * 1000.0) as i64, 4800.0], [(NOW * 1000.0) as i64, null]]}),
            NOW,
            900.0,
        )
        .unwrap();
        assert_eq!(r_clamp.grid_renewable_pct, Some(100.0));
        assert_eq!(r_clamp.ts, (NOW - 900.0) as i64);

        // Reject zero/negative total, negative renewable, even behind trailing null peer.
        assert!(parse_smard_renewable_share(
            &json!({"series": [[((NOW - 900.0) * 1000.0) as i64, 3000.0], [(NOW * 1000.0) as i64, null]]}),
            &json!({"series": [[((NOW - 900.0) * 1000.0) as i64, 4000.0], [(NOW * 1000.0) as i64, 0.0]]}),
            NOW,
            900.0,
        )
        .is_err());
        assert!(parse_smard_renewable_share(
            &json!({"series": [[(NOW * 1000.0) as i64, 3000.0]]}),
            &json!({"series": [[(NOW * 1000.0) as i64, -50.0]]}),
            NOW,
            900.0,
        )
        .is_err());
        assert!(parse_smard_renewable_share(
            &json!({"series": [[(NOW * 1000.0) as i64, -1.0]]}),
            &json!({"series": [[(NOW * 1000.0) as i64, 4000.0]]}),
            NOW,
            900.0,
        )
        .is_err());

        // SMARD price preserves negative wholesale prices and skips trailing null & future.
        let price = json!({
            "series": [
                [((NOW - 1800.0) * 1000.0) as i64, 42.3],
                [((NOW - 900.0) * 1000.0) as i64, -15.5],
                [(NOW * 1000.0) as i64, null],
                [((NOW + 3600.0) * 1000.0) as i64, 98.7]
            ]
        });
        let rp = parse_smard_price(&price, NOW, 900.0).unwrap();
        assert_eq!(rp.surplus_price_eur_kwh, Some(-0.0155));
        assert_eq!(rp.ts, (NOW - 900.0) as i64);
    }

    #[test]
    fn merge_grid_only_and_hybrid_precedence() {
        let mut ec = Reading::empty((NOW - 120.0) as i64);
        ec.grid_renewable_pct = Some(82.4);
        let mut aw = Reading::empty(NOW as i64);
        aw.surplus_price_eur_kwh = Some(-0.012);

        let snap = merge_readings_default(&[ec, aw]).unwrap();
        assert_eq!(
            snap.to_json(),
            json!({
                "pv_w": 0.0,
                "load_w": 120.0,
                "battery_soc": 0.0,
                "battery_charge_w": 0.0,
                "grid_renewable_pct": 82.4,
                "surplus_price_eur_kwh": -0.012,
                "ts": NOW as i64
            })
        );
    }
}
