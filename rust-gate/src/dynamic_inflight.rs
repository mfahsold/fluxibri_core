//! Dynamic max_inflight — adjust based on measured latency.
//!
//! Pure logic: takes latency samples and returns adjusted inflight limit.
//! Model-agnostic: works for any channel.

/// Latency bucket thresholds (ms).
const FAST_MS: f64 = 500.0;
const MEDIUM_MS: f64 = 2000.0;
const SLOW_MS: f64 = 5000.0;

/// Calculate dynamic max_inflight based on measured latency.
/// Faster channels get higher inflight, slower channels get reduced.
pub fn dynamic_max_inflight(latency_ms: Option<f64>, base: u32) -> u32 {
    if base == 0 {
        return 0; // unbounded stays unbounded
    }
    match latency_ms {
        None => base,                                                // No data: use base
        Some(ms) if ms < FAST_MS => (base + 1).min(4),               // Fast: +1
        Some(ms) if ms < MEDIUM_MS => base,                          // Medium: base
        Some(ms) if ms < SLOW_MS => (base.saturating_sub(1)).max(1), // Slow: -1
        Some(_) => 1,                                                // Very slow: 1
    }
}

/// Latency bucket for fleet scheduling (0=fast, 1=medium, 2=slow, 3=very slow).
pub fn latency_bucket(latency_ms: Option<f64>) -> u32 {
    match latency_ms {
        None => 1, // Unknown: medium
        Some(ms) if ms < FAST_MS => 0,
        Some(ms) if ms < MEDIUM_MS => 1,
        Some(ms) if ms < SLOW_MS => 2,
        Some(_) => 3,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_no_data_uses_base() {
        assert_eq!(dynamic_max_inflight(None, 1), 1);
        assert_eq!(dynamic_max_inflight(None, 2), 2);
    }

    #[test]
    fn test_fast_increases() {
        assert_eq!(dynamic_max_inflight(Some(100.0), 1), 2);
        assert_eq!(dynamic_max_inflight(Some(400.0), 2), 3);
    }

    #[test]
    fn test_fast_capped_at_4() {
        assert_eq!(dynamic_max_inflight(Some(100.0), 4), 4);
    }

    #[test]
    fn test_medium_unchanged() {
        assert_eq!(dynamic_max_inflight(Some(1000.0), 2), 2);
    }

    #[test]
    fn test_slow_decreases() {
        assert_eq!(dynamic_max_inflight(Some(3000.0), 2), 1);
    }

    #[test]
    fn test_very_slow_minimum() {
        assert_eq!(dynamic_max_inflight(Some(10000.0), 3), 1);
    }

    #[test]
    fn test_base_zero_unbounded() {
        assert_eq!(dynamic_max_inflight(None, 0), 0);
        assert_eq!(dynamic_max_inflight(Some(100.0), 0), 0);
        assert_eq!(dynamic_max_inflight(Some(10000.0), 0), 0);
    }

    #[test]
    fn test_latency_bucket() {
        assert_eq!(latency_bucket(None), 1);
        assert_eq!(latency_bucket(Some(100.0)), 0);
        assert_eq!(latency_bucket(Some(1000.0)), 1);
        assert_eq!(latency_bucket(Some(3000.0)), 2);
        assert_eq!(latency_bucket(Some(10000.0)), 3);
    }
}
