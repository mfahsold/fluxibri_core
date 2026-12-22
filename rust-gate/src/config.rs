//! Configuration loading — reads KEY=VALUE env files (powergate.env).
//!
//! The gate is model-agnostic: it reads the channel table and policy from
//! config; no model names are hardcoded.

use crate::policy::Policy;
use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use std::fs;

#[derive(Serialize, Deserialize, Clone, Debug, Default)]
#[serde(default)]
pub struct Channel {
    pub base: String,
    pub capability: String,
    pub draw_w: f64,
    pub models: Vec<String>,
    pub max_inflight: Option<u32>,
    pub timeout_s: Option<f64>,
    pub context_window: Option<u32>,
    pub on_demand: Option<bool>,
    pub text_only: Option<bool>,
    pub host_group: Option<String>,
}

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct GateConfig {
    pub bind: String,
    pub port: u16,
    pub mode: String,
    pub energy_endpoint: String,
    pub channels: HashMap<String, Channel>,
    pub policy: Policy,
}

impl Default for GateConfig {
    fn default() -> Self {
        GateConfig {
            bind: "127.0.0.1".to_string(),
            port: 8091,
            mode: "off".to_string(),
            energy_endpoint: "http://127.0.0.1:9123/energy".to_string(),
            channels: HashMap::new(),
            policy: Policy::default(),
        }
    }
}

/// Parse KEY=VALUE pairs from an env-file style text.
pub fn parse_env_text(text: &str) -> Vec<(String, String)> {
    let mut pairs = Vec::new();
    for line in text.lines() {
        let line = line.trim();
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        if let Some((key, value)) = line.split_once('=') {
            pairs.push((key.trim().to_string(), value.trim().to_string()));
        }
    }
    pairs
}

/// Load a KEY=VALUE env file.
pub fn load_env_file(path: &str) -> std::io::Result<Vec<(String, String)>> {
    let text = fs::read_to_string(path)?;
    Ok(parse_env_text(&text))
}

/// Build a GateConfig from KEY=VALUE pairs (env file contents).
pub fn config_from_pairs(pairs: &[(String, String)]) -> GateConfig {
    let mut cfg = GateConfig::default();
    for (key, value) in pairs {
        match key.as_str() {
            "POWERGATE_BIND" => cfg.bind = value.clone(),
            "POWERGATE_PORT" => {
                if let Ok(port) = value.parse::<u16>() {
                    cfg.port = port;
                }
            }
            "POWERGATE_MODE" => cfg.mode = value.to_lowercase(),
            "ENERGY_ENDPOINT" => cfg.energy_endpoint = value.clone(),
            "CHANNELS_JSON" => {
                if let Ok(channels) = serde_json::from_str::<HashMap<String, Channel>>(value) {
                    cfg.channels = channels;
                }
            }
            "POLICY_JSON" => {
                if let Ok(policy) = serde_json::from_str::<Policy>(value) {
                    cfg.policy = policy;
                }
            }
            _ => {}
        }
    }
    cfg
}

/// Merge real environment variables (win over file values).
pub fn merge_env(mut cfg: GateConfig) -> GateConfig {
    for (key, value) in std::env::vars() {
        match key.as_str() {
            "POWERGATE_BIND" => cfg.bind = value,
            "POWERGATE_PORT" => {
                if let Ok(port) = value.parse::<u16>() {
                    cfg.port = port;
                }
            }
            "POWERGATE_MODE" => cfg.mode = value.to_lowercase(),
            _ => {}
        }
    }
    cfg
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_parse_env_text() {
        let pairs = parse_env_text("A=1\n# comment\nB=two words\n");
        assert_eq!(pairs.len(), 2);
        assert_eq!(pairs[0], ("A".to_string(), "1".to_string()));
        assert_eq!(pairs[1], ("B".to_string(), "two words".to_string()));
    }

    #[test]
    fn test_config_from_pairs_channels() {
        let json = r#"{"c1": {"base": "http://x/v1", "capability": "text", "draw_w": 10.0, "models": ["m1"]}}"#;
        let pairs = vec![("CHANNELS_JSON".to_string(), json.to_string())];
        let cfg = config_from_pairs(&pairs);
        assert_eq!(cfg.channels.len(), 1);
        assert!(cfg.channels.contains_key("c1"));
        assert_eq!(cfg.channels["c1"].capability, "text");
    }

    #[test]
    fn test_config_from_pairs_defaults() {
        let cfg = config_from_pairs(&[]);
        assert_eq!(cfg.port, 8091);
        assert_eq!(cfg.bind, "127.0.0.1");
    }
}
