//! Decode the plant exporter's wire format into policy inputs.
//!
//! Pure decoding, no I/O.

use crate::policy::Signals;
use serde_json::Value;

pub const PV_KEYS: &[&str] = &["pv_w", "solar_generation_w", "generation_w", "pv_power_w"];
pub const LOAD_KEYS: &[&str] = &["load_w", "house_load_w", "consumption_w"];
pub const SOC_KEYS: &[&str] = &[
    "battery_soc",
    "battery_percent",
    "soc",
    "battery_state_percent",
];
pub const CHARGE_KEYS: &[&str] = &["battery_charge_w", "battery_charging_w"];
pub const PRICE_KEYS: &[&str] = &["price_eur_kwh", "eur_per_kwh", "electricity_price_eur_kwh"];
pub const GRID_RENEWABLE_KEYS: &[&str] =
    &["grid_renewable_pct", "renewable_share_pct", "green_grid_pct"];
pub const GRID_CO2_KEYS: &[&str] =
    &["grid_co2_g_kwh", "co2_g_kwh", "carbon_intensity_g_kwh"];
pub const SURPLUS_PRICE_KEYS: &[&str] = &["surplus_price_eur_kwh", "spot_price_eur_kwh"];
pub const TIME_KEYS: &[&str] = &["ts", "timestamp", "updated_at", "time"];
pub const CENT_PRICE_KEYS: &[&str] = &["price_cents"];

/// True if `key` is one of the recognized numeric measurement fields.
pub fn is_measurement_key(key: &str) -> bool {
    PV_KEYS.contains(&key)
        || LOAD_KEYS.contains(&key)
        || SOC_KEYS.contains(&key)
        || CHARGE_KEYS.contains(&key)
        || PRICE_KEYS.contains(&key)
        || CENT_PRICE_KEYS.contains(&key)
        || GRID_RENEWABLE_KEYS.contains(&key)
        || GRID_CO2_KEYS.contains(&key)
        || SURPLUS_PRICE_KEYS.contains(&key)
}

/// True if `key` is recognized as either a measurement or timestamp field.
pub fn is_known_key(key: &str) -> bool {
    is_measurement_key(key) || TIME_KEYS.contains(&key)
}

/// Reject booleans and non-finite values, matching `finite_number`.
pub fn finite_number(raw: &Value) -> Result<f64, String> {
    let value = match raw {
        Value::Bool(_) => return Err("boolean is not a measurement".into()),
        Value::Number(number) => number
            .as_f64()
            .ok_or_else(|| "expected a finite number".to_string())?,
        Value::String(text) => text
            .trim()
            .parse::<f64>()
            .map_err(|_| "expected a finite number".to_string())?,
        _ => return Err("expected a finite number".into()),
    };
    if !value.is_finite() {
        return Err("expected a finite number".into());
    }
    Ok(value)
}

fn signal_value(
    payload: &serde_json::Map<String, Value>,
    keys: &[&str],
    default: Option<f64>,
    minimum: Option<f64>,
    maximum: Option<f64>,
) -> Result<Option<f64>, String> {
    for key in keys {
        if let Some(raw) = payload.get(*key) {
            let value = finite_number(raw).map_err(|error| format!("{key}: {error}"))?;
            if minimum.is_some_and(|min| value < min) || maximum.is_some_and(|max| value > max)
            {
                return Err(format!("{key}: outside the supported range"));
            }
            return Ok(Some(value));
        }
    }
    Ok(default)
}

/// Decode one JSON object into policy `Signals`.
pub fn signals_from(payload: &Value) -> Result<Signals, String> {
    let map = payload
        .as_object()
        .ok_or_else(|| "expected a JSON object".to_string())?;
    let pv = signal_value(map, PV_KEYS, None, Some(0.0), None)?
        .ok_or_else(|| format!("no PV field; accepted: {}", PV_KEYS.join(", ")))?;
    let mut price = signal_value(map, PRICE_KEYS, None, None, None)?;
    if price.is_none() {
        if let Some(cents) = signal_value(map, CENT_PRICE_KEYS, None, None, None)? {
            price = Some(cents / 100.0);
        }
    }
    let defaults = Signals::default();
    let signals = Signals {
        pv_w: pv,
        load_w: signal_value(map, LOAD_KEYS, Some(defaults.load_w), Some(0.0), None)?
            .unwrap_or(defaults.load_w),
        battery_soc: signal_value(
            map,
            SOC_KEYS,
            Some(defaults.battery_soc),
            Some(0.0),
            Some(100.0),
        )?
        .unwrap_or(defaults.battery_soc),
        battery_charge_w: signal_value(
            map,
            CHARGE_KEYS,
            Some(defaults.battery_charge_w),
            Some(0.0),
            None,
        )?
        .unwrap_or(defaults.battery_charge_w),
        price_eur_kwh: price,
        grid_renewable_pct: signal_value(map, GRID_RENEWABLE_KEYS, None, Some(0.0), Some(100.0))?,
        grid_co2_g_kwh: signal_value(map, GRID_CO2_KEYS, None, Some(0.0), None)?,
        surplus_price_eur_kwh: signal_value(map, SURPLUS_PRICE_KEYS, None, None, None)?,
    };
    if !(signals.pv_w - signals.load_w - signals.battery_charge_w).is_finite() {
        return Err("measurements do not yield a finite surplus".into());
    }
    Ok(signals)
}

fn is_leap_year(year: i64) -> bool {
    (year % 4 == 0 && year % 100 != 0) || year % 400 == 0
}

fn days_in_month(year: i64, month: i64) -> i64 {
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

fn parse_ascii_digits(bytes: &[u8]) -> Option<i64> {
    if bytes.is_empty() {
        return None;
    }
    let mut acc: i64 = 0;
    for &b in bytes {
        if !b.is_ascii_digit() {
            return None;
        }
        acc = acc.checked_mul(10)?.checked_add(i64::from(b - b'0'))?;
    }
    Some(acc)
}

fn days_from_civil(year: i64, month: i64, day: i64) -> Option<i64> {
    // Howard Hinnant's civil-to-days algorithm; 1970-01-01 is day 0.
    let year = if month <= 2 {
        year.checked_sub(1)?
    } else {
        year
    };
    let era = if year >= 0 {
        year
    } else {
        year.checked_sub(399)?
    } / 400;
    let yoe = year.checked_sub(era.checked_mul(400)?)?;
    let doy = (153i64
        .checked_mul(month.checked_add(if month > 2 { -3 } else { 9 })?)?
        .checked_add(2)?
        / 5)
    .checked_add(day)?
    .checked_sub(1)?;
    let doe = yoe
        .checked_mul(365)?
        .checked_add(yoe / 4)?
        .checked_sub(yoe / 100)?
        .checked_add(doy)?;
    era.checked_mul(146097)?
        .checked_add(doe)?
        .checked_sub(719468)
}

/// Parse the ISO 8601 forms an exporter emits into epoch seconds.
///
/// Supports `YYYY-MM-DD[T ]HH:MM[:SS[.frac]][Z|±HH:MM|±HHMM]` and date-only values.
/// Naive timestamps are interpreted as UTC. Rejects non-ASCII input, invalid
/// calendar dates, and out-of-range years (`1970..=9999`) fail-closed.
pub fn parse_iso8601(raw: &str) -> Result<f64, String> {
    let text = raw.trim();
    let invalid = || format!("expected ISO 8601 timestamp, got {raw:?}");
    if !text.is_ascii() {
        return Err(invalid());
    }
    let bytes = text.as_bytes();
    if bytes.len() < 10 || bytes[4] != b'-' || bytes[7] != b'-' {
        return Err(invalid());
    }
    let year = parse_ascii_digits(&bytes[0..4]).ok_or_else(invalid)?;
    let month = parse_ascii_digits(&bytes[5..7]).ok_or_else(invalid)?;
    let day = parse_ascii_digits(&bytes[8..10]).ok_or_else(invalid)?;
    if !(1970..=9999).contains(&year)
        || !(1..=12).contains(&month)
        || day < 1
        || day > days_in_month(year, month)
    {
        return Err(invalid());
    }
    let days = days_from_civil(year, month, day).ok_or_else(invalid)?;
    let mut whole_seconds = days.checked_mul(86400).ok_or_else(invalid)?;
    let mut fraction = 0.0_f64;

    if bytes.len() > 10 {
        let sep = bytes[10];
        let rest = if sep == b'T' || sep == b't' {
            &bytes[11..]
        } else if sep == b' ' {
            let mut idx = 11;
            while idx < bytes.len() && bytes[idx] == b' ' {
                idx += 1;
            }
            &bytes[idx..]
        } else {
            return Err(invalid());
        };
        if rest.len() < 5 || rest[2] != b':' {
            return Err(invalid());
        }
        let hour = parse_ascii_digits(&rest[0..2]).ok_or_else(invalid)?;
        let minute = parse_ascii_digits(&rest[3..5]).ok_or_else(invalid)?;
        if !(0..=23).contains(&hour) || !(0..=59).contains(&minute) {
            return Err(invalid());
        }
        let mut pos = 5usize;
        let mut second = 0i64;
        if pos < rest.len() && rest[pos] == b':' {
            if rest.len() < pos + 3 {
                return Err(invalid());
            }
            second = parse_ascii_digits(&rest[pos + 1..pos + 3]).ok_or_else(invalid)?;
            if !(0..=60).contains(&second) {
                return Err(invalid());
            }
            pos += 3;
            if pos < rest.len() && rest[pos] == b'.' {
                pos += 1;
                let frac_start = pos;
                while pos < rest.len() && rest[pos].is_ascii_digit() {
                    pos += 1;
                }
                if pos == frac_start {
                    return Err(invalid());
                }
                let mut num = 0.0_f64;
                let mut denom = 1.0_f64;
                for &digit in &rest[frac_start..pos.min(frac_start + 9)] {
                    num = num * 10.0 + f64::from(digit - b'0');
                    denom *= 10.0;
                }
                fraction = num / denom;
            }
        }
        let mut zone_offset: i64 = 0;
        if pos < rest.len() {
            let tz = &rest[pos..];
            if tz == b"Z" || tz == b"z" {
                zone_offset = 0;
            } else if tz[0] == b'+' || tz[0] == b'-' {
                let sign: i64 = if tz[0] == b'-' { -1 } else { 1 };
                let digits = &tz[1..];
                let (hours, minutes) = if digits.len() == 5 && digits[2] == b':' {
                    (
                        parse_ascii_digits(&digits[0..2]).ok_or_else(invalid)?,
                        parse_ascii_digits(&digits[3..5]).ok_or_else(invalid)?,
                    )
                } else if digits.len() == 4 {
                    (
                        parse_ascii_digits(&digits[0..2]).ok_or_else(invalid)?,
                        parse_ascii_digits(&digits[2..4]).ok_or_else(invalid)?,
                    )
                } else {
                    return Err(invalid());
                };
                if !(0..=23).contains(&hours) || !(0..=59).contains(&minutes) {
                    return Err(invalid());
                }
                zone_offset = hours
                    .checked_mul(3600)
                    .and_then(|h| h.checked_add(minutes.checked_mul(60)?))
                    .and_then(|total| sign.checked_mul(total))
                    .ok_or_else(invalid)?;
            } else {
                return Err(invalid());
            }
        }
        let time_of_day = hour
            .checked_mul(3600)
            .and_then(|v| v.checked_add(minute.checked_mul(60)?))
            .and_then(|v| v.checked_add(second))
            .ok_or_else(invalid)?;
        whole_seconds = whole_seconds
            .checked_add(time_of_day)
            .and_then(|v| v.checked_sub(zone_offset))
            .ok_or_else(invalid)?;
    }
    let seconds = whole_seconds as f64 + fraction;
    if !seconds.is_finite() {
        return Err(invalid());
    }
    Ok(seconds)
}

/// Read the exporter's optional sample timestamp.
pub fn sample_timestamp(payload: &Value) -> Result<Option<f64>, String> {
    let map = match payload.as_object() {
        Some(map) => map,
        None => return Ok(None),
    };
    for key in TIME_KEYS {
        let Some(raw) = map.get(*key) else {
            continue;
        };
        let invalid =
            || format!("{key}: expected a timestamp in epoch seconds, milliseconds or ISO 8601");
        match raw {
            Value::String(text) => {
                if let Ok(seconds) = finite_number(raw) {
                    return Ok(Some(if seconds > 1e11 {
                        seconds / 1000.0
                    } else {
                        seconds
                    }));
                }
                return parse_iso8601(text).map(Some).map_err(|_| invalid());
            }
            _ => {
                let seconds = finite_number(raw).map_err(|_| invalid())?;
                return Ok(Some(if seconds > 1e11 {
                    seconds / 1000.0
                } else {
                    seconds
                }));
            }
        }
    }
    Ok(None)
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn accepts_documented_aliases_and_defaults() {
        let signals = signals_from(&json!({
            "generation_w": "420.5",
            "consumption_w": 120,
            "battery_percent": 80,
            "battery_charging_w": 10,
            "price_cents": 25,
        }))
        .unwrap();
        assert_eq!(signals.pv_w, 420.5);
        assert_eq!(signals.load_w, 120.0);
        assert_eq!(signals.battery_soc, 80.0);
        assert_eq!(signals.battery_charge_w, 10.0);
        assert_eq!(signals.price_eur_kwh, Some(0.25));

        let defaults = signals_from(&json!({"pv_w": 0})).unwrap();
        assert_eq!(defaults.load_w, 120.0);
        assert_eq!(defaults.battery_soc, 0.0);
        assert!(defaults.price_eur_kwh.is_none());
    }

    #[test]
    fn rejects_missing_and_invalid_measurements() {
        for payload in [
            json!([]),
            json!({}),
            json!({"pv_w": true}),
            json!({"pv_w": -1}),
            json!({"pv_w": 100, "load_w": -1}),
            json!({"pv_w": 100, "battery_soc": 101}),
            json!({"pv_w": 100, "battery_soc": "nan"}),
        ] {
            assert!(signals_from(&payload).is_err(), "{payload}");
        }
        let error = signals_from(&json!({"pv_w": 100, "load_w": "bad"})).unwrap_err();
        assert!(error.starts_with("load_w:"));
    }

    #[test]
    fn parses_epoch_milliseconds_and_iso_timestamps() {
        assert_eq!(
            sample_timestamp(&json!({"ts": 1700000000})).unwrap(),
            Some(1700000000.0)
        );
        assert_eq!(
            sample_timestamp(&json!({"ts": 1700000000000i64})).unwrap(),
            Some(1700000000.0)
        );
        assert_eq!(
            sample_timestamp(&json!({"updated_at": "2023-11-14T22:13:20Z"})).unwrap(),
            Some(1700000000.0)
        );
        assert_eq!(
            sample_timestamp(&json!({"time": "2023-11-14T23:13:20+01:00"})).unwrap(),
            Some(1700000000.0)
        );
        assert_eq!(
            sample_timestamp(&json!({"timestamp": "2023-11-14T22:13:20.25Z"})).unwrap(),
            Some(1700000000.25)
        );
        assert_eq!(sample_timestamp(&json!({"pv_w": 1})).unwrap(), None);
        for bad in [
            json!({"ts": true}),
            json!({"ts": "not-a-time"}),
            json!({"ts": "inf"}),
        ] {
            assert!(sample_timestamp(&bad).is_err(), "{bad}");
        }
    }

    #[test]
    fn rejects_non_ascii_offsets_calendar_rollovers_and_out_of_range_years() {
        // Non-ASCII 4-byte UTF-8 timezone offset previously panicked on &offset[..2].
        assert!(parse_iso8601("2026-01-01T00:00:00+€1").is_err());
        assert!(parse_iso8601("2026-01-01T00:00:00-€1").is_err());
        // Calendar rollovers must fail closed.
        assert!(parse_iso8601("2026-02-31T00:00:00Z").is_err());
        assert!(parse_iso8601("2026-02-29T00:00:00Z").is_err());
        assert!(parse_iso8601("2026-04-31T00:00:00Z").is_err());
        assert!(parse_iso8601("2024-02-29T12:00:00Z").is_ok());
        // Huge or pre-epoch years must fail closed without integer overflow.
        assert!(parse_iso8601("999999999999999-01-01T00:00:00Z").is_err());
        assert!(parse_iso8601("10000-01-01T00:00:00Z").is_err());
        assert!(parse_iso8601("1969-12-31T23:59:59Z").is_err());
        // Compact ±HHMM offsets and space separators remain supported.
        assert_eq!(parse_iso8601("2023-11-14T23:13:20+0100").unwrap(), 1700000000.0);
        assert_eq!(parse_iso8601("2023-11-14 22:13:20Z").unwrap(), 1700000000.0);
    }

    #[test]
    fn decodes_energy_v2_aliases_and_rejects_invalid_values() {
        let s1 = signals_from(&json!({
            "pv_w": 0,
            "grid_renewable_pct": 82.4,
            "grid_co2_g_kwh": 95.0,
            "surplus_price_eur_kwh": -0.05,
        }))
        .unwrap();
        assert_eq!(s1.grid_renewable_pct, Some(82.4));
        assert_eq!(s1.grid_co2_g_kwh, Some(95.0));
        assert_eq!(s1.surplus_price_eur_kwh, Some(-0.05));

        let s2 = signals_from(&json!({
            "pv_w": 0,
            "renewable_share_pct": 78,
            "green_grid_pct": 40,
            "co2_g_kwh": 110,
            "carbon_intensity_g_kwh": 200,
            "spot_price_eur_kwh": -0.02,
        }))
        .unwrap();
        assert_eq!(s2.grid_renewable_pct, Some(78.0));
        assert_eq!(s2.grid_co2_g_kwh, Some(110.0));
        assert_eq!(s2.surplus_price_eur_kwh, Some(-0.02));

        let s3 = signals_from(&json!({
            "pv_w": 0,
            "green_grid_pct": 100.0,
            "carbon_intensity_g_kwh": 0.0,
        }))
        .unwrap();
        assert_eq!(s3.grid_renewable_pct, Some(100.0));
        assert_eq!(s3.grid_co2_g_kwh, Some(0.0));
        assert_eq!(s3.surplus_price_eur_kwh, None);

        for bad in [
            json!({"pv_w": 0, "grid_renewable_pct": -0.1}),
            json!({"pv_w": 0, "grid_renewable_pct": 100.1}),
            json!({"pv_w": 0, "grid_renewable_pct": "nan"}),
            json!({"pv_w": 0, "grid_renewable_pct": true}),
            json!({"pv_w": 0, "renewable_share_pct": null}),
            json!({"pv_w": 0, "grid_co2_g_kwh": -1}),
            json!({"pv_w": 0, "co2_g_kwh": "inf"}),
            json!({"pv_w": 0, "surplus_price_eur_kwh": "nan"}),
            json!({"pv_w": 0, "spot_price_eur_kwh": false}),
        ] {
            assert!(signals_from(&bad).is_err(), "{bad}");
        }
    }
}
