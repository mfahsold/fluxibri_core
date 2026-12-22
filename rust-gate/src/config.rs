//! Configuration loading — reads powergate.env or channels.json.
//!
//! The gate is model-agnostic: it reads the channel table from config
//! and routes based on capability, not model name.

use serde::{Deserialize, Serialize};
use std::collections::HashMap;

#[derive(Serialize, Deserialize, Clone, Debug)]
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
}

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct GateConfig {
    pub bind: String,
    pub port: u16,
    pub mode: String,
    pub energy_endpoint: String,
    pub channels: HashMap<String, Channel>,
}

impl Default for GateConfig {
    fn default() -> Self {
        GateConfig {
            bind: "127.0.0.1".to_string(),
            port: 8091,
            mode: "off".to_string(),
            energy_endpoint: "http://127.0.0.1:9123/energy".to_string(),
            channels: HashMap::new(),
        }
    }
}
