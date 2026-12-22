//! Auto-failover — when a channel's circuit is open, route to the next
//! eligible channel with the same capability.
//!
//! Model-agnostic: works on capabilities, not model names.

use crate::circuits::Circuits;

/// Given a list of candidate channels (name, capability, models) and a
/// circuit breaker, return the first channel whose circuit is not open.
pub fn select_failover(
    channels: &[(String, String, Vec<String>)],
    capability: &str,
    circuits: &Circuits,
    now: f64,
) -> Option<String> {
    for (name, cap, _models) in channels {
        if cap != capability {
            continue;
        }
        if circuits.wait_seconds(name, now) == 0 {
            return Some(name.clone());
        }
    }
    None
}

/// Check if failover is needed for a given channel.
pub fn needs_failover(circuits: &Circuits, channel: &str, now: f64) -> bool {
    circuits.wait_seconds(channel, now) > 0
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_failover_picks_open_circuit() {
        let circuits = Circuits::new(3, 30.0);
        // Open circuit for "ch1"
        circuits.record("ch1", false, None, 0.0);
        circuits.record("ch1", false, None, 1.0);
        circuits.record("ch1", false, None, 2.0);

        let channels = vec![
            (
                "ch1".to_string(),
                "text".to_string(),
                vec!["model-a".to_string()],
            ),
            (
                "ch2".to_string(),
                "text".to_string(),
                vec!["model-b".to_string()],
            ),
        ];

        let result = select_failover(&channels, "text", &circuits, 2.5);
        assert_eq!(result, Some("ch2".to_string()));
    }

    #[test]
    fn test_failover_none_when_all_open() {
        let circuits = Circuits::new(3, 30.0);
        circuits.record("ch1", false, None, 0.0);
        circuits.record("ch1", false, None, 1.0);
        circuits.record("ch1", false, None, 2.0);
        circuits.record("ch2", false, None, 0.0);
        circuits.record("ch2", false, None, 1.0);
        circuits.record("ch2", false, None, 2.0);

        let channels = vec![
            (
                "ch1".to_string(),
                "text".to_string(),
                vec!["model-a".to_string()],
            ),
            (
                "ch2".to_string(),
                "text".to_string(),
                vec!["model-b".to_string()],
            ),
        ];

        let result = select_failover(&channels, "text", &circuits, 2.5);
        assert_eq!(result, None);
    }

    #[test]
    fn test_needs_failover() {
        let circuits = Circuits::new(3, 30.0);
        circuits.record("ch1", false, None, 0.0);
        circuits.record("ch1", false, None, 1.0);
        circuits.record("ch1", false, None, 2.0);
        assert!(needs_failover(&circuits, "ch1", 2.5));
        assert!(!needs_failover(&circuits, "ch2", 2.5));
    }
}
