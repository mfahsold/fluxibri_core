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

fn days_from_civil(year: i64, month: i64, day: i64) -> i64 {
    // Howard Hinnant's civil-to-days algorithm; 1970-01-01 is day 0.
    let year = if month <= 2 { year - 1 } else { year };
    let era = if year >= 0 { year } else { year - 399 } / 400;
    let yoe = year - era * 400;
    let doy = (153 * (month + if month > 2 { -3 } else { 9 }) + 2) / 5 + day - 1;
    let doe = yoe * 365 + yoe / 4 - yoe / 100 + doy;
    era * 146097 + doe - 719468
}

/// Parse the ISO 8601 forms an exporter emits into epoch seconds.
///
/// Supports `YYYY-MM-DD[T ]HH:MM[:SS[.frac]][Z|±HH:MM]` and date-only values.
/// Naive timestamps are interpreted as UTC, matching Python `telemetry.py`.
pub fn parse_iso8601(raw: &str) -> Result<f64, String> {
    let text = raw.trim();
    let invalid = || format!("expected ISO 8601 timestamp, got {raw:?}");
    let (date, rest) = if let Some((date, rest)) = text.split_once('T') {
        (date, Some(rest))
    } else if let Some((date, rest)) = text.split_once(' ') {
        (date, Some(rest.trim_start()))
    } else if let Some((date, rest)) = text.split_once('t') {
        (date, Some(rest))
    } else {
        (text, None)
    };
    let mut date_parts = date.split('-');
    let year: i64 = date_parts
        .next()
        .and_then(|v| v.parse().ok())
        .ok_or_else(invalid)?;
    let month: i64 = date_parts
        .next()
        .and_then(|v| v.parse().ok())
        .ok_or_else(invalid)?;
    let day: i64 = date_parts
        .next()
        .and_then(|v| v.parse().ok())
        .ok_or_else(invalid)?;
    if date_parts.next().is_some() || !(1..=12).contains(&month) || !(1..=31).contains(&day) {
        return Err(invalid());
    }
    let mut seconds = (days_from_civil(year, month, day) * 86400) as f64;
    if let Some(rest) = rest {
        let (time, zone) = if let Some(time) = rest.strip_suffix('Z') {
            (time, Some(0i64))
        } else if let Some(time) = rest.strip_suffix('z') {
            (time, Some(0i64))
        } else if let Some(index) = rest.rfind(['+', '-']) {
            let (time, offset) = rest.split_at(index);
            let sign = if offset.starts_with('-') { -1 } else { 1 };
            let offset = &offset[1..];
            let (hours, minutes) = if let Some((h, m)) = offset.split_once(':') {
                (h, m)
            } else if offset.len() == 4 {
                (&offset[..2], &offset[2..])
            } else {
                return Err(invalid());
            };
            let hours: i64 = hours.parse().map_err(|_| invalid())?;
            let minutes: i64 = minutes.parse().map_err(|_| invalid())?;
            if hours > 23 || minutes > 59 {
                return Err(invalid());
            }
            (time, Some(sign * (hours * 3600 + minutes * 60)))
        } else {
            (rest, None)
        };
        let mut time_parts = time.split(':');
        let hour: i64 = time_parts
            .next()
            .and_then(|v| v.parse().ok())
            .ok_or_else(invalid)?;
        let minute: i64 = time_parts
            .next()
            .and_then(|v| v.parse().ok())
            .ok_or_else(invalid)?;
        let second_part = time_parts.next().unwrap_or("0");
        if time_parts.next().is_some() || hour > 23 || minute > 59 || hour < 0 || minute < 0 {
            return Err(invalid());
        }
        let (second_text, fraction_text) = match second_part.split_once('.') {
            Some((sec, frac)) => (sec, Some(frac)),
            None => (second_part, None),
        };
        let second: i64 = second_text.parse().map_err(|_| invalid())?;
        if !(0..=60).contains(&second) {
            return Err(invalid());
        }
        let fraction = if let Some(frac) = fraction_text {
            if frac.is_empty() || !frac.chars().all(|c| c.is_ascii_digit()) {
                return Err(invalid());
            }
            format!("0.{frac}").parse::<f64>().map_err(|_| invalid())?
        } else {
            0.0
        };
        seconds += (hour * 3600 + minute * 60 + second) as f64 + fraction;
        if let Some(offset) = zone {
            seconds -= offset as f64;
        }
    }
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
