//! Trend and window estimates from one ordered snapshot of surplus samples.
//!
//! Port of `powergate/forecast.py`.

use serde::{Deserialize, Serialize};

pub const TREND_RETENTION_S: f64 = 900.0;
pub const TREND_MIN_SAMPLES: usize = 3;
pub const TREND_DEADBAND_W_PER_MIN: f64 = 0.2;
pub const TREND_MAX_POINTS: usize = 128;

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
pub struct Trend {
    pub w_per_min: Option<f64>,
    pub samples: usize,
    pub window_s: i64,
}

fn sample_points(points: &[(f64, f64)]) -> Vec<(f64, f64)> {
    let count = points.len();
    if count <= TREND_MAX_POINTS {
        return points.to_vec();
    }
    (0..TREND_MAX_POINTS)
        .map(|i| points[i * (count - 1) / (TREND_MAX_POINTS - 1)])
        .collect()
}

fn median(values: &mut [f64]) -> Option<f64> {
    if values.is_empty() {
        return None;
    }
    values.sort_by(|a, b| a.total_cmp(b));
    let mid = values.len() / 2;
    if values.len().is_multiple_of(2) {
        Some((values[mid - 1] + values[mid]) / 2.0)
    } else {
        Some(values[mid])
    }
}

fn round_to(value: f64, digits: i32) -> f64 {
    format!("{:.*}", digits as usize, value)
        .parse()
        .unwrap_or(value)
}

/// Theil–Sen slope in watts per minute, robust to isolated outliers.
fn slope(sampled: &[(f64, f64)]) -> f64 {
    let start = sampled[0].0;
    let timed: Vec<(f64, f64)> = sampled
        .iter()
        .map(|(stamp, watts)| ((stamp - start) / 60.0, *watts))
        .collect();
    let mut slopes = Vec::new();
    for i in 0..timed.len() {
        for j in (i + 1)..timed.len() {
            let (earlier, initial) = timed[i];
            let (later, later_watts) = timed[j];
            let delta = later - earlier;
            if delta > 0.0 {
                slopes.push((later_watts - initial) / delta);
            }
        }
    }
    median(&mut slopes).map_or(0.0, |value| round_to(value, 2))
}

fn project_window(
    slope: f64,
    stamp: f64,
    surplus: f64,
    now: f64,
    threshold: f64,
) -> (Option<f64>, Option<f64>) {
    let current = surplus + slope * (now - stamp) / 60.0;
    if !current.is_finite() {
        return (None, None);
    }
    if current < threshold {
        if slope <= TREND_DEADBAND_W_PER_MIN {
            return (None, None);
        }
        let start = (threshold - current) / slope * 60.0;
        if start <= TREND_RETENTION_S {
            (Some(round_to(start, 1)), None)
        } else {
            (None, None)
        }
    } else {
        if slope >= -TREND_DEADBAND_W_PER_MIN {
            return (Some(0.0), None);
        }
        let close = (threshold - current) / slope * 60.0;
        if close <= TREND_RETENTION_S {
            (Some(0.0), Some(round_to(close, 1)))
        } else {
            (Some(0.0), None)
        }
    }
}

/// Return the trend and projected opening/remaining seconds.
pub fn estimate(
    points: &[(f64, f64)],
    now: f64,
    threshold: Option<f64>,
) -> (Trend, Option<f64>, Option<f64>) {
    let count = points.len();
    if count < TREND_MIN_SAMPLES {
        return (
            Trend {
                w_per_min: None,
                samples: count,
                window_s: 0,
            },
            None,
            None,
        );
    }
    let sampled = sample_points(points);
    let w_per_min = slope(&sampled);
    let (last_stamp, last_surplus) = points[count - 1];
    let finite = w_per_min.is_finite();
    let trend = Trend {
        w_per_min: if finite { Some(w_per_min) } else { None },
        samples: count,
        window_s: (last_stamp - points[0].0).round() as i64,
    };
    if !finite {
        return (trend, None, None);
    }
    match threshold {
        None => (trend, None, None),
        Some(threshold) => {
            let (start, length) =
                project_window(w_per_min, last_stamp, last_surplus, now, threshold);
            (trend, start, length)
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn too_few_samples_report_no_slope() {
        let (trend, start, len) = estimate(&[(0.0, 100.0), (10.0, 120.0)], 20.0, Some(150.0));
        assert_eq!(
            trend,
            Trend {
                w_per_min: None,
                samples: 2,
                window_s: 0
            }
        );
        assert_eq!((start, len), (None, None));
    }

    #[test]
    fn rising_surplus_projects_opening_window() {
        let points = vec![(0.0, 100.0), (60.0, 160.0), (120.0, 220.0)];
        let (trend, start, len) = estimate(&points, 180.0, Some(350.0));
        assert_eq!(trend.w_per_min, Some(60.0));
        assert_eq!(trend.samples, 3);
        assert_eq!(trend.window_s, 120);
        // At t=180 the current surplus is 280 W; it reaches 350 W after 70 s.
        assert_eq!(start, Some(70.0));
        assert_eq!(len, None);
    }

    #[test]
    fn falling_surplus_projects_remaining_window() {
        let points = vec![(0.0, 400.0), (60.0, 340.0), (120.0, 280.0)];
        let (trend, start, len) = estimate(&points, 120.0, Some(200.0));
        assert_eq!(trend.w_per_min, Some(-60.0));
        assert_eq!(start, Some(0.0));
        assert_eq!(len, Some(80.0));
    }

    #[test]
    fn flat_surplus_opens_or_waits_without_a_window() {
        let points = vec![(0.0, 200.0), (60.0, 200.0), (120.0, 200.0)];
        let (trend, start, len) = estimate(&points, 120.0, Some(150.0));
        assert_eq!(trend.w_per_min, Some(0.0));
        assert_eq!((start, len), (Some(0.0), None));
        let (_trend, start, len) = estimate(&points, 120.0, Some(300.0));
        assert_eq!((start, len), (None, None));
    }
}
