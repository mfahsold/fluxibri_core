//! Configuration loading — reads KEY=VALUE env files (powergate.env).
//!
//! The gate is model-agnostic: it reads the channel table and policy from
//! config; no model names are hardcoded beyond the documented defaults.

use crate::network::{self, NetworkProfile};
use crate::policy::{Models, Policy};
use std::path::{Path, PathBuf};
use serde::{Deserialize, Serialize};
use std::collections::{BTreeMap, HashMap};
use std::fs;

pub const LOCAL_HOST_GROUP: &str = "local";

pub const DEFAULT_TIMEOUTS: &[(&str, f64)] = &[
    ("text", 600.0),
    ("vision", 120.0),
    ("voice", 30.0),
    ("image", 600.0),
    ("model3d", 600.0),
];

fn default_timeout(capability: &str) -> f64 {
    DEFAULT_TIMEOUTS
        .iter()
        .find(|(name, _)| *name == capability)
        .map(|(_, timeout)| *timeout)
        .unwrap_or(600.0)
}

fn deserialize_present_string<'de, D>(deserializer: D) -> Result<Option<String>, D::Error>
where
    D: serde::Deserializer<'de>,
{
    String::deserialize(deserializer).map(Some)
}

fn deserialize_present_bool<'de, D>(deserializer: D) -> Result<Option<bool>, D::Error>
where
    D: serde::Deserializer<'de>,
{
    bool::deserialize(deserializer).map(Some)
}

#[derive(Serialize, Deserialize, Clone, Debug, Default)]
#[serde(default, deny_unknown_fields)]
pub struct Channel {
    #[serde(skip)]
    pub name: String,
    pub base: String,
    pub capability: String,
    pub draw_w: f64,
    pub models: Vec<String>,
    pub max_inflight: Option<u32>,
    pub timeout_s: Option<f64>,
    pub context_window: Option<u32>,
    pub context_counter: Option<String>,
    pub context_margin_tokens: Option<u32>,
    pub session_base: Option<String>,
    pub params: Option<BTreeMap<String, serde_json::Value>>,
    pub headers: Option<HashMap<String, String>>,
    pub forced_tool_params: Option<BTreeMap<String, serde_json::Value>>,
    pub on_demand: Option<bool>,
    pub text_only: Option<bool>,
    pub host_group: Option<String>,
    #[serde(
        default,
        deserialize_with = "deserialize_present_string",
        skip_serializing_if = "Option::is_none"
    )]
    pub io_host_group: Option<String>,
    #[serde(
        default,
        deserialize_with = "deserialize_present_bool",
        skip_serializing_if = "Option::is_none"
    )]
    pub default: Option<bool>,
    #[serde(
        default,
        deserialize_with = "deserialize_present_string",
        skip_serializing_if = "Option::is_none"
    )]
    pub family: Option<String>,
    #[serde(
        default,
        deserialize_with = "deserialize_present_string",
        skip_serializing_if = "Option::is_none"
    )]
    pub accelerator: Option<String>,
    #[serde(
        default,
        deserialize_with = "deserialize_present_string",
        skip_serializing_if = "Option::is_none"
    )]
    pub size_class: Option<String>,
}

impl Channel {
    pub fn timeout(&self) -> f64 {
        self.timeout_s
            .unwrap_or_else(|| default_timeout(&self.capability))
    }

    pub fn draw_w(&self) -> f64 {
        self.draw_w
    }

    pub fn on_demand(&self) -> bool {
        self.on_demand.unwrap_or(false)
    }

    pub fn text_only(&self) -> bool {
        self.text_only.unwrap_or(false)
    }

    pub fn is_default(&self) -> bool {
        self.default.unwrap_or(false)
    }

    pub fn context_window(&self) -> u32 {
        self.context_window.unwrap_or(0)
    }

    pub fn context_margin_tokens(&self) -> u32 {
        self.context_margin_tokens.unwrap_or(0)
    }

    pub fn energy_class(&self) -> &'static str {
        match self.capability.as_str() {
            "text" | "model3d" => "burst",
            "vision" => "forward",
            "voice" => "continuous",
            "image" => "render",
            _ => "burst",
        }
    }

    pub fn hostname(&self) -> String {
        let rest = self
            .base
            .strip_prefix("http://")
            .or_else(|| self.base.strip_prefix("https://"))
            .unwrap_or(&self.base);
        let authority = rest.split('/').next().unwrap_or("");
        let host = authority.rsplit('@').next().unwrap_or(authority);
        if let Some(stripped) = host.strip_prefix('[') {
            return stripped.split(']').next().unwrap_or("").to_lowercase();
        }
        host.split(':').next().unwrap_or("").to_lowercase()
    }

    /// Physical host sharing exclusive image resources.
    pub fn physical_group(&self) -> String {
        if let Some(group) = self.host_group.as_deref() {
            if !group.is_empty() {
                return group.to_string();
            }
        }
        let hostname = self.hostname();
        if self.capability == "voice"
            || matches!(hostname.as_str(), "127.0.0.1" | "::1" | "localhost")
        {
            return "local".to_string();
        }
        if hostname.is_empty() {
            "local".to_string()
        } else {
            hostname
        }
    }

    /// Remote board serving this channel's I/O, or empty when local.
    pub fn io_host_group(&self) -> String {
        if let Some(group) = self.io_host_group.as_deref() {
            if !group.is_empty() {
                return if group == LOCAL_HOST_GROUP {
                    String::new()
                } else {
                    group.to_string()
                };
            }
        }
        if let Some(group) = self.host_group.as_deref() {
            if !group.is_empty() && group != LOCAL_HOST_GROUP {
                return group.to_string();
            }
        }
        let hostname = self.hostname();
        if hostname.is_empty() || matches!(hostname.as_str(), "127.0.0.1" | "::1" | "localhost") {
            String::new()
        } else {
            hostname
        }
    }
}

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
pub struct PoolMember {
    pub model: String,
    #[serde(default)]
    pub tools: Vec<String>,
    #[serde(default)]
    pub text_only: bool,
    #[serde(default)]
    pub quality_rank: Option<i32>,
    #[serde(default)]
    pub floor: String,
    #[serde(default)]
    pub role: String,
}

#[derive(Serialize, Deserialize, Clone, Debug, Default)]
pub struct ModelAlias {
    pub name: String,
    pub members: Vec<PoolMember>,
}

#[derive(Clone, Debug, Default)]
pub struct ModelPools {
    pub small: Vec<PoolMember>,
    pub large: Vec<PoolMember>,
    pub aliases: BTreeMap<String, ModelAlias>,
}

#[derive(Clone, Debug)]
pub struct GateConfig {
    pub bind: String,
    pub port: u16,
    pub listen_backlog: u32,
    pub mode: String,
    pub energy_endpoint: String,
    pub energy_timeout: f64,
    pub energy_ttl: f64,
    pub energy_stale_max: f64,
    pub context_count_timeout_s: f64,
    pub upstream_base: String,
    pub bypass: String,
    pub channels: BTreeMap<String, Channel>,
    pub policy: Policy,
    pub models: Models,
    pub routes: BTreeMap<String, (String, String)>,
    pub voice_model: String,
    pub vision_model: String,
    pub model_pools: ModelPools,
    pub network_profile: NetworkProfile,
    raw_small: String,
    raw_large: String,
    raw_vision: String,
    raw_voice: String,
    raw_model_voice: String,
    raw_pools: String,
    raw_network_config: String,
    env_file_path: Option<PathBuf>,
    network_override: Option<PathBuf>,
}

impl Default for GateConfig {
    fn default() -> Self {
        let defaults = Models::default();
        GateConfig {
            bind: "127.0.0.1".to_string(),
            port: 8091,
            listen_backlog: 32,
            mode: "on".to_string(),
            energy_endpoint: String::new(),
            energy_timeout: 3.0,
            energy_ttl: 10.0,
            energy_stale_max: 30.0,
            context_count_timeout_s: 5.0,
            upstream_base: "http://127.0.0.1:8080/v1".to_string(),
            bypass: String::new(),
            channels: BTreeMap::new(),
            policy: Policy::default(),
            models: defaults.clone(),
            routes: BTreeMap::new(),
            voice_model: String::new(),
            vision_model: String::new(),
            model_pools: ModelPools::default(),
            network_profile: NetworkProfile::lan(),
            raw_small: defaults.small,
            raw_large: defaults.large,
            raw_vision: String::new(),
            raw_voice: String::new(),
            raw_model_voice: String::new(),
            raw_pools: String::new(),
            raw_network_config: String::new(),
            env_file_path: None,
            network_override: None,
        }
    }
}

impl GateConfig {
    pub fn default_channel(&self) -> Option<&Channel> {
        let explicit: Vec<&Channel> = self
            .channels
            .values()
            .filter(|channel| channel.capability == "text" && channel.is_default())
            .collect();
        if explicit.len() == 1 {
            return Some(explicit[0]);
        } else if explicit.len() > 1 {
            return None;
        }
        if let Some(named) = self.channels.get("text") {
            if named.capability == "text" {
                return Some(named);
            }
        }
        let text: Vec<&Channel> = self
            .channels
            .values()
            .filter(|channel| channel.capability == "text")
            .collect();
        if text.len() == 1 {
            Some(text[0])
        } else {
            None
        }
    }

    pub fn channel_for_capability(&self, capability: &str) -> Option<&Channel> {
        self.channels
            .values()
            .find(|channel| channel.capability == capability)
    }

    pub fn max_inflight(&self, channel: &Channel) -> u32 {
        self.channels
            .values()
            .filter(|other| other.base == channel.base)
            .map(|other| other.max_inflight.unwrap_or(0))
            .max()
            .unwrap_or(0)
    }

    /// Where an advertised model is served. Unknown names ride the text channel.
    pub fn route_for(&self, model: &str) -> Option<(String, String)> {
        if let Some(hit) = self.routes.get(model) {
            return Some(hit.clone());
        }
        if let Some((channel, bare)) = model.split_once(':') {
            if !bare.is_empty() && self.channels.contains_key(channel) {
                return Some((channel.to_string(), bare.to_string()));
            }
        }
        self.default_channel()
            .map(|channel| (channel.name.clone(), model.to_string()))
    }

    pub fn routes_model(&self, model: &str) -> bool {
        if self.routes.contains_key(model) {
            return true;
        }
        match model.split_once(':') {
            Some((channel, bare)) => !bare.is_empty() && self.channels.contains_key(channel),
            None => false,
        }
    }

    fn primary_model_for_channel(&self, channel: &Channel) -> String {
        for tier in [&self.models.large, &self.models.small] {
            if !tier.is_empty() {
                if let Some((name, served)) = self.route_for(tier) {
                    if name == channel.name && !served.is_empty() {
                        return served;
                    }
                }
            }
        }
        for (name, served) in self.routes.values() {
            if name == &channel.name && !served.is_empty() {
                return served.clone();
            }
        }
        if let Some(first) = channel.models.first() {
            return first.clone();
        }
        if !self.models.large.is_empty() {
            self.models.large.clone()
        } else {
            self.models.small.clone()
        }
    }

    pub fn swarm_members(&self) -> Vec<PoolMember> {
        if let Some(explicit) = self.model_pools.aliases.get("swarm") {
            return explicit.members.clone();
        }
        let mut members = Vec::new();
        let mut seen_channels = std::collections::BTreeSet::new();
        if let Some(fleet) = self.model_pools.aliases.get("fleet") {
            for member in &fleet.members {
                if let Some((channel_name, _)) = self.route_for(&member.model) {
                    if let Some(channel) = self.channels.get(&channel_name) {
                        if channel.capability == "text" && seen_channels.insert(channel_name) {
                            members.push(member.clone());
                        }
                    }
                }
            }
        }
        let mut remaining: Vec<&Channel> = self
            .channels
            .values()
            .filter(|channel| {
                channel.capability == "text" && !seen_channels.contains(channel.name.as_str())
            })
            .collect();
        let default_name = self
            .default_channel()
            .map(|channel| channel.name.as_str())
            .unwrap_or("");
        remaining.sort_by(|left, right| {
            let key = |channel: &Channel| {
                (
                    if channel.on_demand() { 1 } else { 0 },
                    if channel.name == default_name { 0 } else { 1 },
                    std::cmp::Reverse(channel.context_window()),
                    channel.name.clone(),
                )
            };
            key(left).cmp(&key(right))
        });
        for channel in remaining {
            let served = self.primary_model_for_channel(channel);
            if served.is_empty() {
                continue;
            }
            seen_channels.insert(channel.name.clone());
            members.push(PoolMember {
                model: format!("{}:{}", channel.name, served),
                tools: Vec::new(),
                text_only: channel.text_only(),
                quality_rank: None,
                floor: String::new(),
                role: channel.capability.clone(),
            });
        }
        members
    }

    /// Concise human-readable summary printed by `fluxibri-gate --check`.
    pub fn describe(&self) -> String {
        let policy = &self.policy;
        let bypass = if self.bypass.is_empty() {
            "disabled".to_string()
        } else {
            format!("set ({} chars)", self.bypass.len())
        };
        let energy = if self.energy_endpoint.is_empty() {
            "not configured (gating bypassed)".to_string()
        } else {
            format!(
                "{} (timeout {}s, ttl {}s, stale after {}s)",
                self.energy_endpoint, self.energy_timeout, self.energy_ttl, self.energy_stale_max
            )
        };
        let channels = self
            .channels
            .values()
            .map(|c| format!("{}({}/{})", c.name, c.capability, c.energy_class()))
            .collect::<Vec<_>>()
            .join(", ");
        let session = if self.voice_model.is_empty() {
            "no voice channel".to_string()
        } else {
            format!("voice via VOICE_ALIAS={}", self.voice_model)
        };
        let mut peers = Vec::new();
        if !self.model_pools.small.is_empty() {
            let list = self
                .model_pools
                .small
                .iter()
                .map(|m| m.model.as_str())
                .collect::<Vec<_>>()
                .join("/");
            peers.push(format!("small={list}"));
        }
        if !self.model_pools.large.is_empty() {
            let list = self
                .model_pools
                .large
                .iter()
                .map(|m| m.model.as_str())
                .collect::<Vec<_>>()
                .join("/");
            peers.push(format!("large={list}"));
        }
        let peers_text = if peers.is_empty() {
            "none".to_string()
        } else {
            peers.join(", ")
        };
        let green_grid = if policy.allow_green_grid {
            format!(
                "enabled (renewable >= {} %, price <= {} EUR/kWh, co2 <= {} g/kWh)",
                policy.green_grid_min_renewable_pct,
                policy.green_grid_max_price_eur_kwh,
                policy.green_grid_max_co2_g_kwh
            )
        } else {
            "disabled".to_string()
        };
        let budget = if policy.background_energy_budget_wh > 0.0 {
            format!("{} Wh/day background", policy.background_energy_budget_wh)
        } else {
            "none (power thresholds only)".to_string()
        };
        let upstream = self
            .default_channel()
            .map(|c| c.base.as_str())
            .unwrap_or(&self.upstream_base);
        [
            "powergate config ok".to_string(),
            format!("  bind            {}:{}", self.bind, self.port),
            format!("  listen backlog  {}", self.listen_backlog),
            format!("  context count   timeout {}s", self.context_count_timeout_s),
            format!("  upstream        {upstream}"),
            format!("  channels        {channels}"),
            format!("  session         {session}"),
            format!("  mode            {}", self.mode),
            format!("  energy          {energy}"),
            format!("  models          small={} large={}", self.models.small, self.models.large),
            format!("  model peers     {peers_text}"),
            format!(
                "  policy          reserve {} W, small >= {} W, large >= {} W, batch >= {} W",
                policy.reserve_w,
                policy.small_threshold_w,
                policy.large_threshold_w,
                policy.batch_threshold_w
            ),
            format!(
                "  retry           interactive {} s, scarcity {} s, background {} s; low PV below {} W",
                policy.interactive_retry_after_s,
                policy.scarcity_retry_after_s,
                policy.background_retry_after_s,
                policy.low_production_w
            ),
            format!(
                "  battery         floor {} %, buffer {} %",
                policy.battery_floor, policy.battery_buffer
            ),
            format!("  green grid      {green_grid}"),
            format!("  budget          {budget}"),
            format!("  bypass          {bypass}"),
        ]
        .join("\n")
    }

    /// Machine-readable validated configuration emitted by `fluxibri-gate --check --json`.
    pub fn to_check_json(&self) -> serde_json::Value {
        let default_channel = self
            .default_channel()
            .map(|c| c.name.as_str())
            .unwrap_or("");
        let upstream = self
            .default_channel()
            .map(|c| c.base.as_str())
            .unwrap_or(&self.upstream_base);
        let channels: BTreeMap<String, serde_json::Value> = self
            .channels
            .iter()
            .map(|(name, ch)| {
                let max_slots = ch.max_inflight.unwrap_or(0);
                (
                    name.clone(),
                    serde_json::json!({
                        "base": ch.base,
                        "capability": ch.capability,
                        "energy_class": ch.energy_class(),
                        "models": ch.models,
                        "draw_w": ch.draw_w,
                        "host_group": ch.host_group.clone().unwrap_or_default(),
                        "io_host_group": ch.io_host_group(),
                        "physical_group": ch.physical_group(),
                        "family": ch.family.clone().unwrap_or_default(),
                        "accelerator": ch.accelerator.clone().unwrap_or_default(),
                        "size_class": ch.size_class.clone().unwrap_or_default(),
                        "max_slots": max_slots,
                        "max_inflight": max_slots,
                        "on_demand": ch.on_demand(),
                        "text_only": ch.text_only(),
                        "default": ch.is_default(),
                        "timeout": ch.timeout(),
                        "session_base": ch.session_base.clone().unwrap_or_default(),
                        "context_window": ch.context_window(),
                        "context_counter": ch.context_counter.clone().unwrap_or_default(),
                        "context_margin_tokens": ch.context_margin_tokens(),
                        "params": ch.params.clone().unwrap_or_default(),
                        "forced_tool_params": ch.forced_tool_params.clone().unwrap_or_default(),
                    }),
                )
            })
            .collect();
        let routes: BTreeMap<String, [String; 2]> = self
            .routes
            .iter()
            .map(|(model, (channel, upstream_model))| {
                (model.clone(), [channel.clone(), upstream_model.clone()])
            })
            .collect();
        let model_aliases: BTreeMap<String, serde_json::Value> = self
            .model_pools
            .aliases
            .iter()
            .map(|(name, alias)| {
                (
                    name.clone(),
                    serde_json::json!({
                        "members": alias.members,
                        "ordered": true,
                    }),
                )
            })
            .collect();
        let active = self.network_profile.active();
        let network_profile = serde_json::json!({
            "mode": active["mode"],
            "revision": active["revision"],
            "hosts": self.network_profile.hosts,
        });
        serde_json::json!({
            "ok": true,
            "mode": self.mode,
            "bind": self.bind,
            "port": self.port,
            "listen_backlog": self.listen_backlog,
            "context_count_timeout_s": self.context_count_timeout_s,
            "upstream": upstream,
            "endpoint": self.energy_endpoint,
            "timeout": self.energy_timeout,
            "ttl": self.energy_ttl,
            "stale_max": self.energy_stale_max,
            "models": {
                "small": self.models.small,
                "large": self.models.large,
            },
            "vision_model": self.vision_model,
            "voice_model": self.voice_model,
            "default_channel": default_channel,
            "channels": channels,
            "routes": routes,
            "model_pools": {
                "small": self.model_pools.small,
                "large": self.model_pools.large,
            },
            "model_aliases": model_aliases,
            "swarm_members": self.swarm_members(),
            "policy": self.policy,
            "network_profile": network_profile,
        })
    }
}

fn is_http_url(url: &str) -> bool {
    let trimmed = url.trim();
    if trimmed.is_empty() || trimmed.chars().any(char::is_whitespace) {
        return false;
    }
    let rest = match trimmed
        .strip_prefix("http://")
        .or_else(|| trimmed.strip_prefix("https://"))
    {
        Some(rest) => rest,
        None => return false,
    };
    let authority = rest.split('/').next().unwrap_or("");
    !authority.is_empty() && rest.starts_with(authority)
}

fn valid_host_group(value: &str) -> bool {
    if value.is_empty() || value.len() > 63 {
        return false;
    }
    let mut chars = value.chars();
    match chars.next() {
        Some(first) if first.is_ascii_lowercase() || first.is_ascii_digit() => {}
        _ => return false,
    }
    chars.all(|ch| ch.is_ascii_lowercase() || ch.is_ascii_digit() || matches!(ch, '.' | '_' | '-'))
}

fn valid_channel_family(value: &str) -> bool {
    !value.is_empty()
        && value
            .bytes()
            .all(|byte| {
                byte.is_ascii_lowercase()
                    || byte.is_ascii_digit()
                    || matches!(byte, b'.' | b'_' | b'-')
            })
}

/// Parse KEY=VALUE pairs from an env-file style text.
pub fn parse_env_text(text: &str) -> std::io::Result<Vec<(String, String)>> {
    let mut pairs = Vec::new();
    for (index, line) in text.lines().enumerate() {
        let line = line.trim();
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        let line = line.strip_prefix("export ").unwrap_or(line).trim();
        let malformed = || {
            std::io::Error::new(
                std::io::ErrorKind::InvalidData,
                format!("invalid env file line {}: expected KEY=VALUE", index + 1),
            )
        };
        let (key, value) = line.split_once('=').ok_or_else(malformed)?;
        let key = key.trim();
        if key.is_empty() {
            return Err(malformed());
        }
        let value = value.trim();
        let value = if value.len() >= 2
            && ((value.starts_with('"') && value.ends_with('"'))
                || (value.starts_with('\'') && value.ends_with('\'')))
        {
            &value[1..value.len() - 1]
        } else {
            value
        };
        pairs.push((key.to_string(), value.to_string()));
    }
    Ok(pairs)
}

/// Load a KEY=VALUE env file.
pub fn load_env_file(path: &str) -> std::io::Result<Vec<(String, String)>> {
    let text = fs::read_to_string(path)?;
    parse_env_text(&text)
}

fn parse_number(key: &str, value: &str, minimum: f64) -> Result<f64, String> {
    let number = value
        .trim()
        .parse::<f64>()
        .map_err(|_| format!("{key} must be a number"))?;
    if !number.is_finite() {
        return Err(format!("{key} must be finite"));
    }
    if number < minimum {
        return Err(format!("{key} must be >= {minimum}"));
    }
    Ok(number)
}

fn validate_channel(name: &str, channel: &Channel) -> Result<(), String> {
    let base = channel.base.trim().trim_end_matches('/');
    if name.trim().is_empty() || !is_http_url(base) {
        return Err("invalid CHANNELS_JSON".into());
    }
    if !matches!(
        channel.capability.as_str(),
        "text" | "vision" | "voice" | "image" | "model3d"
    ) {
        return Err("invalid CHANNELS_JSON".into());
    }
    if !channel.draw_w.is_finite() || channel.draw_w < 0.0 {
        return Err("invalid CHANNELS_JSON".into());
    }
    if channel
        .timeout_s
        .map(|timeout| !timeout.is_finite() || timeout <= 0.0)
        .unwrap_or(false)
    {
        return Err("invalid CHANNELS_JSON".into());
    }
    if channel.models.iter().any(|model| model.trim().is_empty()) {
        return Err("invalid CHANNELS_JSON".into());
    }
    let window = channel.context_window.unwrap_or(0);
    let counter = channel.context_counter.as_deref().unwrap_or("");
    if (window > 0 && (channel.capability != "text" || !matches!(counter, "chat" | "responses")))
        || (!counter.is_empty() && window == 0)
    {
        return Err("invalid CHANNELS_JSON".into());
    }
    let margin = channel.context_margin_tokens.unwrap_or(0);
    if margin > 0 && margin >= window {
        return Err("invalid CHANNELS_JSON".into());
    }
    if channel.text_only.unwrap_or(false)
        && (channel.capability != "text"
            || channel
                .forced_tool_params
                .as_ref()
                .is_some_and(|params| !params.is_empty()))
    {
        return Err("invalid CHANNELS_JSON".into());
    }
    if let Some(params) = &channel.forced_tool_params {
        if params
            .iter()
            .any(|(tool, fields)| tool.trim().is_empty() || !fields.is_object())
        {
            return Err("invalid CHANNELS_JSON".into());
        }
    }
    if let Some(group) = &channel.host_group {
        if !valid_host_group(group) {
            return Err("invalid CHANNELS_JSON".into());
        }
    }
    if let Some(group) = &channel.io_host_group {
        if !valid_host_group(group) {
            return Err("invalid CHANNELS_JSON: io_host_group must be a lowercase host label".into());
        }
    }
    if channel.default.is_some() && channel.capability != "text" {
        return Err("invalid CHANNELS_JSON: default is only allowed on text channels".into());
    }
    if let Some(family) = &channel.family {
        if !valid_channel_family(family) {
            return Err("invalid CHANNELS_JSON".into());
        }
    }
    if let Some(accelerator) = &channel.accelerator {
        if !matches!(accelerator.as_str(), "gpu" | "npu" | "cpu" | "apple") {
            return Err("invalid CHANNELS_JSON".into());
        }
    }
    if let Some(size_class) = &channel.size_class {
        if !matches!(size_class.as_str(), "small" | "medium" | "large") {
            return Err("invalid CHANNELS_JSON".into());
        }
    }
    if let Some(session_base) = &channel.session_base {
        if !session_base.is_empty() && !is_http_url(session_base) {
            return Err("invalid CHANNELS_JSON".into());
        }
    }
    Ok(())
}

fn parse_channels(value: &str) -> Result<BTreeMap<String, Channel>, String> {
    let mut channels: BTreeMap<String, Channel> =
        serde_json::from_str(value).map_err(|_| "invalid CHANNELS_JSON".to_string())?;
    if channels.is_empty() {
        return Err("invalid CHANNELS_JSON".into());
    }
    for (name, channel) in channels.iter_mut() {
        channel.name = name.clone();
        validate_channel(name, channel)?;
        channel.base = channel.base.trim().trim_end_matches('/').to_string();
        if let Some(base) = &channel.session_base {
            channel.session_base = Some(base.trim().trim_end_matches('/').to_string());
        }
    }
    Ok(channels)
}

fn parse_pool_members(raw: &serde_json::Value, label: &str) -> Result<Vec<PoolMember>, String> {
    let entries = raw
        .as_array()
        .ok_or_else(|| format!("{label} must be a list"))?;
    let mut members = Vec::new();
    for entry in entries {
        let object = entry
            .as_object()
            .ok_or_else(|| format!("{label} member must be an object"))?;
        if object
            .keys()
            .any(|key| !matches!(key.as_str(), "model" | "tools" | "text_only"
                | "quality_rank" | "floor" | "role"))
        {
            return Err(format!("{label} member has unsupported fields"));
        }
        let model = object
            .get("model")
            .and_then(serde_json::Value::as_str)
            .filter(|value| !value.is_empty() && value.trim() == *value)
            .ok_or_else(|| format!("{label} needs a model name"))?;
        let tools = match object.get("tools") {
            None => Vec::new(),
            Some(tools) => tools
                .as_array()
                .ok_or_else(|| format!("{label} tools must be a list"))?
                .iter()
                .map(|tool| {
                    tool.as_str()
                        .filter(|value| !value.is_empty() && value.trim() == *value)
                        .map(str::to_string)
                        .ok_or_else(|| format!("{label} needs a list of tool names"))
                })
                .collect::<Result<Vec<_>, _>>()?,
        };
        let text_only = match object.get("text_only") {
            None => false,
            Some(serde_json::Value::Bool(value)) => *value,
            Some(_) => return Err(format!("{label} text_only must be a boolean")),
        };
        if text_only && !tools.is_empty() {
            return Err(format!(
                "{label} text_only cannot be enabled with forced tools"
            ));
        }
        let quality_rank = match object.get("quality_rank") {
            None => None,
            Some(serde_json::Value::Number(value)) => {
                let number = value
                    .as_i64()
                    .ok_or_else(|| format!("{label} quality_rank must be an integer"))?;
                if number < 0 || number > i64::from(i32::MAX) {
                    return Err(format!(
                        "{label} quality_rank must be between 0 and {}",
                        i32::MAX
                    ));
                }
                Some(number as i32)
            }
            Some(_) => return Err(format!("{label} quality_rank must be an integer")),
        };
        let floor = match object.get("floor") {
            None => String::new(),
            Some(serde_json::Value::String(value)) => {
                if !matches!(value.as_str(), "small" | "large") {
                    return Err(format!("{label} floor must be 'small' or 'large'"));
                }
                value.clone()
            }
            Some(_) => return Err(format!("{label} floor must be 'small' or 'large'")),
        };
        let role = match object.get("role") {
            None => String::new(),
            Some(serde_json::Value::String(value)) => {
                if value.trim().is_empty() || value.trim() != value {
                    return Err(format!("{label} role must be a non-empty label"));
                }
                value.clone()
            }
            Some(_) => return Err(format!("{label} role must be a non-empty label")),
        };
        members.push(PoolMember {
            model: model.to_string(),
            tools,
            text_only,
            quality_rank,
            floor,
            role,
        });
    }
    Ok(members)
}

fn load_model_pools(
    raw: &str,
    models: &Models,
    routes: &BTreeMap<String, (String, String)>,
    channels: &BTreeMap<String, Channel>,
) -> Result<ModelPools, String> {
    if raw.trim().is_empty() {
        return Ok(ModelPools::default());
    }
    let entries: serde_json::Value =
        serde_json::from_str(raw).map_err(|_| "invalid MODEL_POOLS_JSON".to_string())?;
    let object = entries
        .as_object()
        .ok_or_else(|| "invalid MODEL_POOLS_JSON".to_string())?;
    if object
        .keys()
        .any(|key| !matches!(key.as_str(), "small" | "large" | "aliases"))
    {
        return Err("invalid MODEL_POOLS_JSON".into());
    }
    let member_target = |member: &PoolMember| -> Option<(String, String)> {
        if let Some((channel_name, served)) = member.model.split_once(':') {
            if let Some(channel) = channels.get(channel_name) {
                if channel.models.iter().any(|model| model == served) {
                    return Some((channel_name.to_string(), served.to_string()));
                }
            }
        }
        routes.get(&member.model).cloned()
    };
    let mut pools = ModelPools::default();
    for (tier, primary_model) in [("small", &models.small), ("large", &models.large)] {
        let Some(raw_members) = object.get(tier) else {
            continue;
        };
        let label = format!("MODEL_POOLS_JSON {tier}");
        let members = parse_pool_members(raw_members, &label)?;
        let primary = routes.get(primary_model).cloned();
        let mut seen = std::collections::BTreeSet::new();
        if let Some(primary) = &primary {
            seen.insert(primary.clone());
        }
        let mut configured = Vec::new();
        for member in members {
            let target = member_target(&member);
            let valid = match (&target, &primary) {
                (Some(target), Some(_)) if !seen.contains(target) => {
                    let channel = channels.get(&target.0);
                    channel.is_some_and(|channel| {
                        channel.capability == "text"
                            && !(channel.text_only() && !member.tools.is_empty())
                            && channel.draw_w > 0.0
                            && channel.max_inflight.unwrap_or(0) > 0
                    })
                }
                _ => false,
            };
            if valid {
                let target = target.unwrap();
                seen.insert(target.clone());
                let mut member = if member.floor.is_empty() {
                    PoolMember { floor: tier.to_string(), ..member }
                } else {
                    member
                };
                if member.role.is_empty() {
                    member.role = channels
                        .get(&target.0)
                        .map(|channel| channel.capability.clone())
                        .unwrap_or_default();
                }
                configured.push(member);
            } else {
                return Err(format!(
                    "MODEL_POOLS_JSON {tier} model must be a distinct configured text route with max_inflight and a measured draw_w"
                ));
            }
        }
        if tier == "small" {
            pools.small = configured;
        } else {
            pools.large = configured;
        }
    }
    if let Some(raw_aliases) = object.get("aliases") {
        let aliases = raw_aliases
            .as_object()
            .ok_or_else(|| "invalid MODEL_POOLS_JSON aliases".to_string())?;
        for (name, raw_members) in aliases {
            if name.trim().is_empty()
                || name.trim() != name
                || routes.contains_key(name)
                || [models.small.as_str(), models.large.as_str()].contains(&name.as_str())
            {
                return Err("invalid MODEL_POOLS_JSON alias name".into());
            }
            let label = format!("MODEL_POOLS_JSON alias {name}");
            let members = parse_pool_members(raw_members, &label)?;
            let mut seen = std::collections::BTreeSet::new();
            let mut configured = Vec::new();
            for member in members {
                let target = member_target(&member);
                let valid = target.as_ref().is_some_and(|target| {
                    !seen.contains(target)
                        && channels.get(&target.0).is_some_and(|channel| {
                            channel.capability == "text"
                                && channel.draw_w > 0.0
                                && channel.max_inflight.unwrap_or(0) > 0
                        })
                });
                if valid {
                    let target = target.unwrap();
                    seen.insert(target.clone());
                    let mut member = member;
                    if member.role.is_empty() {
                        member.role = channels
                            .get(&target.0)
                            .map(|channel| channel.capability.clone())
                            .unwrap_or_default();
                    }
                    configured.push(member);
                } else {
                    return Err(format!(
                        "{label} model must be a distinct configured text route with max_inflight and a measured draw_w"
                    ));
                }
            }
            if configured.is_empty() {
                return Err(format!("{label} must be a non-empty list of members"));
            }
            pools.aliases.insert(
                name.clone(),
                ModelAlias {
                    name: name.clone(),
                    members: configured,
                },
            );
        }
    }
    Ok(pools)
}

/// True when `bind` is a loopback address (`localhost`, `127.0.0.0/8`, `::1`).
pub fn is_loopback_bind(bind: &str) -> bool {
    let trimmed = bind.trim();
    trimmed.eq_ignore_ascii_case("localhost")
        || trimmed
            .parse::<std::net::IpAddr>()
            .map(|ip| ip.is_loopback())
            .unwrap_or(false)
}

/// Apply validated values from either the env file or the process environment.
/// Error messages identify the key, never the potentially sensitive value.
pub fn apply_pairs(cfg: &mut GateConfig, pairs: &[(String, String)]) -> Result<(), String> {
    for (key, value) in pairs {
        match key.as_str() {
            "POWERGATE_BIND" => {
                if value.trim().is_empty() {
                    return Err("invalid POWERGATE_BIND".into());
                }
                cfg.bind = value.trim().to_string();
            }
            "POWERGATE_PORT" => {
                cfg.port = value
                    .trim()
                    .parse::<u16>()
                    .ok()
                    .filter(|port| *port != 0)
                    .ok_or("POWERGATE_PORT must be a number between 1 and 65535")?;
            }
            "POWERGATE_LISTEN_BACKLOG" => {
                let backlog = value
                    .trim()
                    .parse::<u32>()
                    .ok()
                    .filter(|value| *value >= 1)
                    .ok_or("invalid POWERGATE_LISTEN_BACKLOG")?;
                cfg.listen_backlog = backlog;
            }
            "FLUXIBRI_NETWORK_CONFIG" => {
                cfg.raw_network_config = value.trim().to_string();
            }
            "POWERGATE_MODE" => {
                let mode = value.trim().to_ascii_lowercase();
                if mode != "on" && mode != "off" {
                    return Err("invalid POWERGATE_MODE".into());
                }
                cfg.mode = mode;
            }
            "UPSTREAM_BASE" => {
                cfg.upstream_base = value.trim().trim_end_matches('/').to_string();
                if !is_http_url(&cfg.upstream_base) {
                    return Err("invalid UPSTREAM_BASE".into());
                }
            }
            "ENERGY_ENDPOINT" => {
                cfg.energy_endpoint = value.trim().to_string();
            }
            "ENERGY_TIMEOUT" => {
                cfg.energy_timeout = parse_number("ENERGY_TIMEOUT", value, 0.1)?;
            }
            "ENERGY_TTL" => {
                cfg.energy_ttl = parse_number("ENERGY_TTL", value, 0.0)?;
            }
            "ENERGY_STALE_MAX" => {
                cfg.energy_stale_max = parse_number("ENERGY_STALE_MAX", value, 0.0)?;
            }
            "POWERGATE_CONTEXT_COUNT_TIMEOUT_S" => {
                cfg.context_count_timeout_s =
                    parse_number("POWERGATE_CONTEXT_COUNT_TIMEOUT_S", value, 0.1)?;
            }
            "BYPASS_TOKEN" => {
                let token = value.trim().to_string();
                if !token.is_empty() && token.len() < 12 {
                    return Err("BYPASS_TOKEN must be at least 12 characters or empty".into());
                }
                cfg.bypass = token;
            }
            "MODEL_SMALL" => cfg.raw_small = value.trim().to_string(),
            "MODEL_LARGE" => cfg.raw_large = value.trim().to_string(),
            "MODEL_VISION" => cfg.raw_vision = value.trim().to_string(),
            "VOICE_ALIAS" => cfg.raw_voice = value.trim().to_string(),
            "MODEL_VOICE" => cfg.raw_model_voice = value.trim().to_string(),
            "CHANNELS_JSON" => {
                if !value.trim().is_empty() {
                    cfg.channels = parse_channels(value)?;
                }
            }
            "MODEL_POOLS_JSON" => {
                if !value.trim().is_empty() {
                    // Validated after aliases are resolved in `finalize`.
                    cfg.raw_pools = value.to_string();
                }
            }
            "POLICY_JSON" if !value.trim().is_empty() => {
                let policy =
                    serde_json::from_str::<Policy>(value).map_err(|_| "invalid POLICY_JSON")?;
                let problems = policy.validate();
                if let Some(problem) = problems.first() {
                    return Err(format!("invalid POLICY_JSON: {problem}"));
                }
                cfg.policy = policy;
            }
            _ => {}
        }
    }
    Ok(())
}

fn resolve_alias(
    key: &str,
    raw: &str,
    want: Option<&str>,
    channels: &BTreeMap<String, Channel>,
    default_text: Option<&str>,
) -> Result<(String, String), String> {
    let raw = raw.trim();
    if raw.is_empty() {
        return Err(format!("{key} must not be empty"));
    }
    if let Some((channel_name, model)) = raw.split_once(':') {
        let channel = channels
            .get(channel_name)
            .ok_or_else(|| format!("{key} refers to unknown channel"))?;
        let effective = want.unwrap_or("text");
        if channel.capability != effective {
            return Err(format!("{key}: channel has the wrong capability"));
        }
        if model.is_empty() {
            return Err(format!("{key}: missing model name after channel"));
        }
        return Ok((channel_name.to_string(), model.to_string()));
    }
    if let Some(want) = want {
        let candidates: Vec<&String> = channels
            .iter()
            .filter(|(_, channel)| channel.capability == want)
            .map(|(name, _)| name)
            .collect();
        if candidates.len() != 1 {
            return Err(format!(
                "{key}: model on a {want} capability needs the 'channel:model' form"
            ));
        }
        return Ok((candidates[0].clone(), raw.to_string()));
    }
    let default_text = default_text.ok_or_else(|| format!("{key}: no default text channel"))?;
    Ok((default_text.to_string(), raw.to_string()))
}

/// Validate cross-field constraints and resolve model aliases.
pub fn finalize(cfg: &mut GateConfig) -> Result<(), String> {
    if cfg.listen_backlog == 0 || cfg.listen_backlog > i32::MAX as u32 {
        return Err("POWERGATE_LISTEN_BACKLOG must be between 1 and 2147483647".into());
    }
    let explicit_network = if cfg.raw_network_config.trim().is_empty() {
        None
    } else {
        Some(cfg.raw_network_config.as_str())
    };
    let network_path = if explicit_network.is_some() {
        network::profile_path(explicit_network, cfg.env_file_path.as_deref())
    } else if let Some(override_path) = &cfg.network_override {
        Some(override_path.clone())
    } else {
        network::profile_path(None, cfg.env_file_path.as_deref())
    };
    let profile = network::load(network_path.as_deref())
        .map_err(|error| format!("Network profile: {error}"))?;
    cfg.energy_endpoint = network::endpoint(&cfg.energy_endpoint, &profile)
        .map_err(|error| format!("Network endpoint: {error}"))?;
    cfg.upstream_base = network::endpoint(&cfg.upstream_base, &profile)
        .map_err(|error| format!("Network endpoint: {error}"))?;
    if !cfg.energy_timeout.is_finite() || cfg.energy_timeout < 0.1 {
        return Err("ENERGY_TIMEOUT must be >= 0.1".into());
    }
    if !cfg.energy_ttl.is_finite() || cfg.energy_ttl < 0.0 {
        return Err("ENERGY_TTL must be >= 0".into());
    }
    if !cfg.energy_stale_max.is_finite() || cfg.energy_stale_max < 0.0 {
        return Err("ENERGY_STALE_MAX must be >= 0".into());
    }
    if !cfg.context_count_timeout_s.is_finite() || cfg.context_count_timeout_s < 0.1 {
        return Err("POWERGATE_CONTEXT_COUNT_TIMEOUT_S must be >= 0.1".into());
    }
    if cfg.energy_ttl > cfg.energy_stale_max {
        return Err("ENERGY_TTL must not exceed ENERGY_STALE_MAX".into());
    }
    if cfg.mode == "on" && cfg.energy_endpoint.trim().is_empty() {
        return Err(
            "ENERGY_ENDPOINT is required when gating is on; use POWERGATE_MODE=off to bypass"
                .into(),
        );
    }
    if !cfg.energy_endpoint.trim().is_empty() && !is_http_url(&cfg.energy_endpoint) {
        return Err("ENERGY_ENDPOINT must be an http(s) URL".into());
    }
    if !is_http_url(&cfg.upstream_base) {
        return Err("UPSTREAM_BASE must be an http(s) URL".into());
    }
    for channel in cfg.channels.values_mut() {
        if channel.name.is_empty() {
            // Fill below after we know the map key; validation happens in the
            // next loop once names and rewritten endpoints are assigned.
        }
        channel.base = network::endpoint(&channel.base, &profile)
            .map_err(|error| format!("Network endpoint: {error}"))?;
        if let Some(session_base) = &channel.session_base {
            let rewritten = network::endpoint(session_base, &profile)
                .map_err(|error| format!("Network endpoint: {error}"))?;
            channel.session_base = Some(rewritten);
        }
    }
    if cfg.bind.trim().is_empty() {
        return Err("POWERGATE_BIND must not be empty".into());
    }
    if !is_loopback_bind(&cfg.bind) {
        return Err("POWERGATE_BIND must be a loopback address".into());
    }
    if !cfg.bypass.is_empty() && cfg.bypass.len() < 12 {
        return Err("BYPASS_TOKEN must be at least 12 characters or empty".into());
    }
    cfg.upstream_base = cfg.upstream_base.trim().trim_end_matches('/').to_string();
    for (name, channel) in cfg.channels.iter_mut() {
        if channel.name.is_empty() {
            channel.name = name.clone();
        }
        validate_channel(name, channel)?;
        channel.base = channel.base.trim().trim_end_matches('/').to_string();
        if let Some(session_base) = &channel.session_base {
            channel.session_base = Some(session_base.trim().trim_end_matches('/').to_string());
        }
    }
    if cfg.channels.is_empty() {
        cfg.channels.insert(
            "text".to_string(),
            Channel {
                name: "text".to_string(),
                base: cfg.upstream_base.clone(),
                capability: "text".to_string(),
                ..Channel::default()
            },
        );
    }
    // Shared endpoint constraints.
    let mut group_by_base: BTreeMap<String, String> = BTreeMap::new();
    let mut capacity_by_base: BTreeMap<String, Option<u32>> = BTreeMap::new();
    for channel in cfg.channels.values() {
        if channel.capability != "voice" {
            let group = channel.physical_group();
            if let Some(previous) = group_by_base.insert(channel.base.clone(), group.clone()) {
                if previous != group {
                    return Err("channel host_group conflicts with a shared endpoint".into());
                }
            }
        }
        if let Some(capacity) = channel.max_inflight.filter(|value| *value > 0) {
            let entry = capacity_by_base
                .entry(channel.base.clone())
                .or_insert(Some(capacity));
            if *entry != Some(capacity) {
                return Err("channel max_inflight conflicts with a shared endpoint".into());
            }
        }
    }
    let text_channels: Vec<String> = cfg
        .channels
        .iter()
        .filter(|(_, channel)| channel.capability == "text")
        .map(|(name, _)| name.clone())
        .collect();
    if !cfg.channels.is_empty() && text_channels.is_empty() {
        return Err("CHANNELS_JSON must carry at least one channel with capability text".into());
    }
    let explicit_defaults: Vec<String> = cfg
        .channels
        .iter()
        .filter(|(_, channel)| channel.capability == "text" && channel.is_default())
        .map(|(name, _)| name.clone())
        .collect();
    if explicit_defaults.len() > 1 {
        return Err(format!(
            "at most one text channel may set default=true (found: {})",
            explicit_defaults.join(", ")
        ));
    }
    let default_text = if explicit_defaults.len() == 1 {
        Some(explicit_defaults[0].clone())
    } else if cfg
        .channels
        .get("text")
        .is_some_and(|channel| channel.capability == "text")
    {
        Some("text".to_string())
    } else if text_channels.len() == 1 {
        Some(text_channels[0].clone())
    } else if !text_channels.is_empty() {
        return Err(
            "with several text channels one must set default=true or be named 'text' (the default route)".into(),
        );
    } else {
        None
    };

    let mut routes: BTreeMap<String, (String, String)> = BTreeMap::new();
    for (name, channel) in &cfg.channels {
        if channel.capability == "model3d" {
            continue;
        }
        for model in &channel.models {
            routes
                .entry(model.clone())
                .or_insert_with(|| (name.clone(), model.clone()));
        }
    }
    let (small, large, vision_model, voice_model, routes) = {
        let mut bind_alias = |key: &str, raw: &str, want: Option<&str>| -> Result<String, String> {
            let (channel, model) =
                resolve_alias(key, raw, want, &cfg.channels, default_text.as_deref())?;
            if let Some(existing) = routes.get(&model) {
                if existing != &(channel.clone(), model.clone()) {
                    let same_base = cfg
                        .channels
                        .get(&existing.0)
                        .zip(cfg.channels.get(&channel))
                        .is_some_and(|(old, new)| {
                            old.base == new.base && old.capability != new.capability
                        });
                    if !same_base {
                        return Err(format!("{key}: model is already routed to another channel"));
                    }
                    let qualified = format!("{channel}:{model}");
                    routes.insert(qualified.clone(), (channel.clone(), model.clone()));
                    return Ok(qualified);
                }
            }
            routes.insert(model.clone(), (channel, model.clone()));
            Ok(model)
        };
        let small = bind_alias("MODEL_SMALL", &cfg.raw_small, None)?;
        let large = bind_alias("MODEL_LARGE", &cfg.raw_large, None)?;
        let vision_model = if cfg.raw_vision.is_empty() {
            String::new()
        } else {
            bind_alias("MODEL_VISION", &cfg.raw_vision, Some("vision"))?
        };
        let voice_alias = if cfg.raw_voice.is_empty() {
            cfg.raw_model_voice.clone()
        } else {
            cfg.raw_voice.clone()
        };
        let voice_model = if voice_alias.is_empty() {
            String::new()
        } else {
            bind_alias("VOICE_ALIAS", &voice_alias, Some("voice"))?
        };
        (small, large, vision_model, voice_model, routes)
    };
    cfg.models.small = small;
    cfg.models.large = large;
    cfg.vision_model = vision_model;
    cfg.voice_model = voice_model;
    if cfg.vision_model.is_empty()
        && cfg
            .channels
            .values()
            .any(|channel| channel.capability == "vision")
    {
        return Err("a vision channel is configured but MODEL_VISION is empty".into());
    }
    if cfg.voice_model.is_empty()
        && cfg
            .channels
            .values()
            .any(|channel| channel.capability == "voice")
    {
        return Err(
            "a voice channel is configured but VOICE_ALIAS (or legacy MODEL_VOICE) is empty".into(),
        );
    }
    cfg.routes = routes;

    cfg.model_pools = load_model_pools(&cfg.raw_pools, &cfg.models, &cfg.routes, &cfg.channels)?;
    cfg.network_profile = profile;
    Ok(())
}

/// Build a GateConfig from KEY=VALUE pairs (env file contents).
pub fn config_from_pairs(pairs: &[(String, String)]) -> Result<GateConfig, String> {
    config_from_pairs_with_env_file(pairs, None)
}

pub fn config_from_pairs_with_env_file(
    pairs: &[(String, String)],
    env_file: Option<&Path>,
) -> Result<GateConfig, String> {
    config_from_pairs_with_options(pairs, env_file, None)
}

pub fn config_from_pairs_with_options(
    pairs: &[(String, String)],
    env_file: Option<&Path>,
    network_override: Option<&Path>,
) -> Result<GateConfig, String> {
    let mut cfg = GateConfig {
        env_file_path: env_file.map(Path::to_path_buf),
        network_override: network_override.map(Path::to_path_buf),
        ..Default::default()
    };
    apply_pairs(&mut cfg, pairs)?;
    finalize(&mut cfg)?;
    Ok(cfg)
}

/// Read the recognized environment keys; unset keys are omitted.
pub fn env_pairs() -> Result<Vec<(String, String)>, String> {
    let mut pairs = Vec::new();
    for key in [
        "POWERGATE_BIND",
        "POWERGATE_PORT",
        "POWERGATE_LISTEN_BACKLOG",
        "POWERGATE_MODE",
        "UPSTREAM_BASE",
        "ENERGY_ENDPOINT",
        "ENERGY_TIMEOUT",
        "ENERGY_TTL",
        "ENERGY_STALE_MAX",
        "POWERGATE_CONTEXT_COUNT_TIMEOUT_S",
        "BYPASS_TOKEN",
        "MODEL_SMALL",
        "MODEL_LARGE",
        "MODEL_VISION",
        "VOICE_ALIAS",
        "MODEL_VOICE",
        "CHANNELS_JSON",
        "MODEL_POOLS_JSON",
        "POLICY_JSON",
        "FLUXIBRI_NETWORK_CONFIG",
    ] {
        match std::env::var(key) {
            Ok(value) => pairs.push((key.to_string(), value)),
            Err(std::env::VarError::NotPresent) => (),
            Err(std::env::VarError::NotUnicode(_)) => return Err(format!("invalid {key}")),
        }
    }
    Ok(pairs)
}

/// Merge real environment variables (win over file values).
pub fn merge_env(mut cfg: GateConfig) -> Result<GateConfig, String> {
    let pairs = env_pairs()?;
    apply_pairs(&mut cfg, &pairs)?;
    finalize(&mut cfg)?;
    Ok(cfg)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_parse_env_text() {
        let pairs = parse_env_text("A=1\n# comment\nexport B=\"two words\"\r\n").unwrap();
        assert_eq!(pairs.len(), 2);
        assert_eq!(pairs[0], ("A".to_string(), "1".to_string()));
        assert_eq!(pairs[1], ("B".to_string(), "two words".to_string()));
    }

    #[test]
    fn malformed_env_lines_fail_without_disclosing_contents() {
        for line in ["private-secret-without-equals", "=private-secret"] {
            let error = parse_env_text(line).unwrap_err().to_string();
            assert!(error.contains("line 1"));
            assert!(!error.contains("private-secret"));
        }
    }

    #[test]
    fn test_config_from_pairs_channels() {
        let json = r#"{"c1": {"base": "http://x/v1", "capability": "text", "draw_w": 10.0, "models": ["m1"]}}"#;
        let pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), json.to_string()),
        ];
        let cfg = config_from_pairs(&pairs).unwrap();
        assert_eq!(cfg.channels.len(), 1);
        assert!(cfg.channels.contains_key("c1"));
        assert_eq!(cfg.channels["c1"].capability, "text");
    }

    #[test]
    fn context_count_timeout_is_validated_and_honoured() {
        let cfg = config_from_pairs(&[("POWERGATE_MODE".into(), "off".into())]).unwrap();
        assert_eq!(cfg.context_count_timeout_s, 5.0);
        let cfg = config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("POWERGATE_CONTEXT_COUNT_TIMEOUT_S".into(), "12.5".into()),
        ])
        .unwrap();
        assert_eq!(cfg.context_count_timeout_s, 12.5);
        for value in ["0", "-1", "nan", "slow"] {
            let error = config_from_pairs(&[
                ("POWERGATE_MODE".into(), "off".into()),
                ("POWERGATE_CONTEXT_COUNT_TIMEOUT_S".into(), value.into()),
            ])
            .unwrap_err();
            assert!(
                error.contains("POWERGATE_CONTEXT_COUNT_TIMEOUT_S"),
                "{value}: {error}"
            );
        }
    }

    #[test]
    fn test_config_from_pairs_defaults() {
        let pairs = vec![("POWERGATE_MODE".to_string(), "off".to_string())];
        let cfg = config_from_pairs(&pairs).unwrap();
        assert_eq!(cfg.port, 8091);
        assert_eq!(cfg.bind, "127.0.0.1");
        assert_eq!(cfg.mode, "off");
        assert_eq!(cfg.energy_endpoint, "");
        assert_eq!(cfg.models.small, "small");
        assert_eq!(cfg.models.large, "large");
        assert!(cfg.channels.contains_key("text"));
        assert_eq!(cfg.channels["text"].base, "http://127.0.0.1:8080/v1");
    }

    #[test]
    fn gating_on_requires_an_energy_endpoint() {
        let error = config_from_pairs(&[]).unwrap_err();
        assert!(error.contains("ENERGY_ENDPOINT"));
        let cfg = config_from_pairs(&[(
            "ENERGY_ENDPOINT".into(),
            "http://127.0.0.1:9123/energy".into(),
        )])
        .unwrap();
        assert_eq!(cfg.mode, "on");
        for bad in [
            "ftp://example.test/energy",
            "not-a-url",
            "http:///missing-host",
        ] {
            let error = config_from_pairs(&[("ENERGY_ENDPOINT".into(), bad.into())]).unwrap_err();
            assert!(error.contains("ENERGY_ENDPOINT"), "{bad}");
        }
    }

    #[test]
    fn energy_timing_fields_are_validated() {
        let cfg = config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("ENERGY_TIMEOUT".into(), "2.5".into()),
            ("ENERGY_TTL".into(), "5".into()),
            ("ENERGY_STALE_MAX".into(), "30".into()),
        ])
        .unwrap();
        assert_eq!(cfg.energy_timeout, 2.5);
        assert_eq!(cfg.energy_ttl, 5.0);
        assert_eq!(cfg.energy_stale_max, 30.0);
        for (key, value) in [
            ("ENERGY_TIMEOUT", "0"),
            ("ENERGY_TIMEOUT", "nan"),
            ("ENERGY_TTL", "-1"),
            ("ENERGY_STALE_MAX", "inf"),
        ] {
            let error = config_from_pairs(&[
                ("POWERGATE_MODE".into(), "off".into()),
                (key.into(), value.into()),
            ])
            .unwrap_err();
            assert!(error.contains(key), "{key}={value}");
        }
        let error = config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("ENERGY_TTL".into(), "60".into()),
            ("ENERGY_STALE_MAX".into(), "30".into()),
        ])
        .unwrap_err();
        assert!(error.contains("ENERGY_TTL"));
    }

    #[test]
    fn invalid_config_does_not_fall_back_to_defaults() {
        for (key, value) in [
            ("POWERGATE_PORT", "0"),
            ("POWERGATE_PORT", "65536"),
            ("POWERGATE_MODE", "typo"),
            ("CHANNELS_JSON", "[1]"),
            ("CHANNELS_JSON", r#"{"test":{}}"#),
            ("CHANNELS_JSON", r#"{}"#),
            ("POLICY_JSON", "{"),
            ("POLICY_JSON", r#"{"reserve_w": -1}"#),
            ("ENERGY_ENDPOINT", ""),
        ] {
            let err = config_from_pairs(&[(key.into(), value.into())]).unwrap_err();
            assert!(
                err.contains(key) || (key == "POLICY_JSON" && err.contains("POLICY_JSON")),
                "{key}: {err}"
            );
        }
    }

    #[test]
    fn unsupported_channel_fields_fail_without_disclosing_their_values() {
        for field in ["timeout", "unknown_field"] {
            let input = format!(
                r#"{{"test":{{"base":"http://example.test","capability":"text","{field}":"private-value"}}}}"#
            );
            let error = config_from_pairs(&[
                ("POWERGATE_MODE".into(), "off".into()),
                ("CHANNELS_JSON".into(), input),
            ])
            .unwrap_err();
            assert_eq!(error, "invalid CHANNELS_JSON");
            assert!(!error.contains("private-value"));
        }
    }

    #[test]
    fn supported_channel_fields_parse_for_production_style_config() {
        let input = r#"{"text":{"base":"http://127.0.0.1:8090/v1/","capability":"text","draw_w":35.0,"params":{"logit_bias":{"258882":-100}},"max_inflight":1,"context_window":8192,"context_counter":"responses"},"vision":{"base":"http://127.0.0.1:8090/v1","capability":"vision","timeout_s":120,"draw_w":35.0,"max_inflight":1,"headers":{"X-Local":"token"}},"voice":{"base":"http://pi.local:8085/","capability":"voice","session_base":"http://127.0.0.1:8090/v1","draw_w":20.0}}"#;
        let cfg = config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), input.into()),
            ("MODEL_SMALL".into(), "text:small".into()),
            ("MODEL_LARGE".into(), "text:large".into()),
            ("MODEL_VISION".into(), "vision:mlx".into()),
            ("VOICE_ALIAS".into(), "voice:chain".into()),
        ])
        .unwrap();
        assert_eq!(cfg.channels["text"].base, "http://127.0.0.1:8090/v1");
        assert_eq!(cfg.channels["text"].timeout(), 600.0);
        assert_eq!(cfg.channels["vision"].timeout(), 120.0);
        assert_eq!(cfg.channels["voice"].base, "http://pi.local:8085");
        assert_eq!(cfg.models.small, "small");
        assert_eq!(cfg.models.large, "large");
        assert_eq!(cfg.vision_model, "mlx");
        assert_eq!(cfg.voice_model, "chain");
        assert_eq!(
            cfg.route_for("small"),
            Some(("text".to_string(), "small".to_string()))
        );
        assert_eq!(
            cfg.route_for("mlx"),
            Some(("vision".to_string(), "mlx".to_string()))
        );
        let multi = config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            (
                "CHANNELS_JSON".into(),
                r#"{"alpha":{"base":"http://127.0.0.1:8088/v1","capability":"text","models":["alpha-m"]},"text":{"base":"http://127.0.0.1:8090/v1","capability":"text"}}"#
                    .into(),
            ),
        ])
        .unwrap();
        assert_eq!(multi.default_channel().map(|c| c.name.as_str()), Some("text"));
        assert_eq!(
            multi.route_for("unconfigured-model"),
            Some(("text".to_string(), "unconfigured-model".to_string()))
        );
    }

    #[test]
    fn validates_context_and_forced_tool_channel_fields() {
        for entry in [
            r#"{"base":"http://example.test","capability":"text","context_window":100,"context_counter":"bad"}"#,
            r#"{"base":"http://example.test","capability":"text","context_counter":"chat"}"#,
            r#"{"base":"http://example.test","capability":"text","context_window":100,"context_counter":"chat","context_margin_tokens":100}"#,
            r#"{"base":"http://example.test","capability":"vision","text_only":true}"#,
            r#"{"base":"http://example.test","capability":"text","forced_tool_params":{"tool":"not-object"}}"#,
            r#"{"base":"http://example.test","capability":"text","host_group":"Bad Group"}"#,
        ] {
            let input = format!(r#"{{"test":{entry}}}"#);
            assert!(
                config_from_pairs(&[
                    ("POWERGATE_MODE".into(), "off".into()),
                    ("CHANNELS_JSON".into(), input),
                ])
                .is_err(),
                "{entry}"
            );
        }
    }

    #[test]
    fn model_pools_validate_against_routes_and_draw_budget() {
        let channels = r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text","draw_w":35.0,"max_inflight":1},"small":{"base":"http://127.0.0.1:8087/v1","capability":"text","draw_w":15.0,"max_inflight":1,"models":["small-peer"]}}"#;
        let pairs = vec![
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.into()),
            ("MODEL_SMALL".into(), "text:small".into()),
            ("MODEL_LARGE".into(), "text:large".into()),
            (
                "MODEL_POOLS_JSON".into(),
                r#"{"small":[{"model":"small:small-peer","tools":["current_time"]}]}"#.into(),
            ),
        ];
        let cfg = config_from_pairs(&pairs).unwrap();
        assert_eq!(cfg.model_pools.small.len(), 1);
        assert_eq!(cfg.model_pools.small[0].model, "small:small-peer");

        let too_heavy = r#"{"small":[{"model":"text:over-budget"}]}"#;
        let mut bad = pairs.clone();
        bad.retain(|(key, _)| key != "MODEL_POOLS_JSON");
        bad.push(("MODEL_POOLS_JSON".into(), too_heavy.into()));
        assert!(config_from_pairs(&bad).is_err());
    }

    #[test]
    fn vision_and_voice_channels_require_aliases() {
        let channels = r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text"},"vision":{"base":"http://127.0.0.1:8082/v1","capability":"vision"},"voice":{"base":"http://pi.local:8085","capability":"voice"}}"#;
        let err = config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.into()),
        ])
        .unwrap_err();
        assert!(err.contains("MODEL_VISION"));
        let err = config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.into()),
            ("MODEL_VISION".into(), "vision:mlx".into()),
        ])
        .unwrap_err();
        assert!(err.contains("VOICE_ALIAS"));
    }

    #[test]
    fn later_sources_override_all_supported_values() {
        let mut cfg = config_from_pairs(&[(
            "ENERGY_ENDPOINT".into(),
            "http://example.test/energy".into(),
        )])
        .unwrap();
        apply_pairs(
            &mut cfg,
            &[
                ("POWERGATE_MODE".into(), "off".into()),
                (
                    "ENERGY_ENDPOINT".into(),
                    "http://example.test/other-energy".into(),
                ),
                (
                    "CHANNELS_JSON".into(),
                    r#"{"test":{"base":"http://example.test","capability":"text"}}"#.into(),
                ),
                ("POLICY_JSON".into(), r#"{"reserve_w":55.0}"#.into()),
            ],
        )
        .unwrap();
        finalize(&mut cfg).unwrap();
        assert_eq!(cfg.mode, "off");
        assert_eq!(cfg.energy_endpoint, "http://example.test/other-energy");
        assert!(cfg.channels.contains_key("test"));
        assert_eq!(cfg.policy.reserve_w, 55.0);
    }

    #[test]
    fn channel_declarative_metadata_parses_and_validates() {
        let valid = r#"{
            "text":{"base":"http://127.0.0.1:8090/v1","capability":"text","family":"gemma","accelerator":"apple","size_class":"large"},
            "gpu":{"base":"http://192.0.2.10:8080/v1","capability":"text","family":"qwen3.5","accelerator":"gpu","size_class":"small"},
            "npu":{"base":"http://192.0.2.11:8080/v1","capability":"text","family":"bailing_v1-a","accelerator":"npu","size_class":"medium"},
            "cpu":{"base":"http://192.0.2.12:8080/v1","capability":"text","family":"lfm","accelerator":"cpu"},
            "bare":{"base":"http://192.0.2.13:8080/v1","capability":"text"}
        }"#;
        let cfg = config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), valid.into()),
        ])
        .unwrap();
        assert_eq!(cfg.channels["text"].family.as_deref(), Some("gemma"));
        assert_eq!(cfg.channels["text"].accelerator.as_deref(), Some("apple"));
        assert_eq!(cfg.channels["text"].size_class.as_deref(), Some("large"));
        assert_eq!(cfg.channels["cpu"].family.as_deref(), Some("lfm"));
        assert_eq!(cfg.channels["cpu"].accelerator.as_deref(), Some("cpu"));
        assert_eq!(cfg.channels["cpu"].size_class, None);
        assert_eq!(cfg.channels["bare"].family, None);
        assert_eq!(cfg.channels["bare"].accelerator, None);
        assert_eq!(cfg.channels["bare"].size_class, None);

        for invalid in [
            r#"{"base":"http://example.test","capability":"text","family":""}"#,
            r#"{"base":"http://example.test","capability":"text","family":" qwen"}"#,
            r#"{"base":"http://example.test","capability":"text","family":"qwen "}"#,
            r#"{"base":"http://example.test","capability":"text","family":"Qwen"}"#,
            r#"{"base":"http://example.test","capability":"text","family":"qwen/3"}"#,
            r#"{"base":"http://example.test","capability":"text","family":"qwén"}"#,
            r#"{"base":"http://example.test","capability":"text","family":null}"#,
            r#"{"base":"http://example.test","capability":"text","family":123}"#,
            r#"{"base":"http://example.test","capability":"text","family":true}"#,
            r#"{"base":"http://example.test","capability":"text","accelerator":""}"#,
            r#"{"base":"http://example.test","capability":"text","accelerator":"GPU"}"#,
            r#"{"base":"http://example.test","capability":"text","accelerator":"tpu"}"#,
            r#"{"base":"http://example.test","capability":"text","accelerator":null}"#,
            r#"{"base":"http://example.test","capability":"text","accelerator":1}"#,
            r#"{"base":"http://example.test","capability":"text","size_class":""}"#,
            r#"{"base":"http://example.test","capability":"text","size_class":"Large"}"#,
            r#"{"base":"http://example.test","capability":"text","size_class":"xl"}"#,
            r#"{"base":"http://example.test","capability":"text","size_class":null}"#,
            r#"{"base":"http://example.test","capability":"text","size_class":false}"#,
        ] {
            let input = format!(r#"{{"text":{invalid}}}"#);
            assert!(
                config_from_pairs(&[
                    ("POWERGATE_MODE".into(), "off".into()),
                    ("CHANNELS_JSON".into(), input),
                ])
                .is_err(),
                "{invalid}"
            );
        }
    }

    #[test]
    fn green_grid_policy_fields_validated_in_policy_json() {
        let cfg = config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            (
                "POLICY_JSON".into(),
                r#"{"allow_green_grid":true,"green_grid_min_renewable_pct":80.5,"green_grid_max_co2_g_kwh":120,"green_grid_max_price_eur_kwh":-0.02}"#.into(),
            ),
        ])
        .unwrap();
        assert!(cfg.policy.allow_green_grid);
        assert_eq!(cfg.policy.green_grid_min_renewable_pct, 80.5);
        assert_eq!(cfg.policy.green_grid_max_co2_g_kwh, 120.0);
        assert_eq!(cfg.policy.green_grid_max_price_eur_kwh, -0.02);

        for invalid in [
            r#"{"allow_green_grid":"true"}"#,
            r#"{"allow_green_grid":1}"#,
            r#"{"green_grid_min_renewable_pct":-0.1}"#,
            r#"{"green_grid_min_renewable_pct":100.1}"#,
            r#"{"green_grid_max_co2_g_kwh":-0.1}"#,
            r#"{"green_grid_max_price_eur_kwh":"0.05"}"#,
            r#"{"green_grid_unknown":1}"#,
        ] {
            assert!(
                config_from_pairs(&[
                    ("POWERGATE_MODE".into(), "off".into()),
                    ("POLICY_JSON".into(), invalid.into()),
                ])
                .is_err(),
                "{invalid}"
            );
        }
    }

    #[test]
    fn channel_default_and_io_host_group_parse_and_validate() {
        let channels = r#"{
            "gpu-text":{"base":"http://127.0.0.1:8188/v1","capability":"text","host_group":"fluxibri-server","models":["gpu-m"],"draw_w":180.0,"max_inflight":2},
            "mac-text":{"base":"http://127.0.0.1:8090/v1","capability":"text","default":true,"models":["mac-m"],"draw_w":35.0,"max_inflight":1},
            "pi-voice":{"base":"http://192.0.2.14:8085","capability":"voice","io_host_group":"pi","draw_w":10.0}
        }"#;
        let cfg = config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.into()),
            ("MODEL_SMALL".into(), "gpu-text:gpu-m".into()),
            ("MODEL_LARGE".into(), "mac-m".into()),
            ("VOICE_ALIAS".into(), "pi-voice:chain".into()),
        ])
        .unwrap();
        assert_eq!(cfg.default_channel().map(|c| c.name.as_str()), Some("mac-text"));
        assert_eq!(
            cfg.route_for("unconfigured-model"),
            Some(("mac-text".to_string(), "unconfigured-model".to_string()))
        );
        assert_eq!(cfg.swarm_members()[0].model, "mac-text:mac-m");
        assert_eq!(cfg.channels["pi-voice"].physical_group(), "local");
        assert_eq!(cfg.channels["pi-voice"].io_host_group(), "pi");

        // Reject two text channels with default=true.
        let two_defaults = r#"{
            "mac-text":{"base":"http://127.0.0.1:8090/v1","capability":"text","default":true},
            "gpu-text":{"base":"http://127.0.0.1:8188/v1","capability":"text","default":true}
        }"#;
        assert!(config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), two_defaults.into()),
        ])
        .is_err());

        // Reject default on non-text capability and invalid types/values.
        for bad in [
            r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text"},"vis":{"base":"http://127.0.0.1:8082/v1","capability":"vision","default":true}}"#,
            r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text"},"vis":{"base":"http://127.0.0.1:8082/v1","capability":"vision","default":false}}"#,
            r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text","default":null}}"#,
            r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text","default":"true"}}"#,
            r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text","default":1}}"#,
            r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text","io_host_group":""}}"#,
            r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text","io_host_group":"Bad Group"}}"#,
            r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text","io_host_group":null}}"#,
            r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text","io_host_group":123}}"#,
        ] {
            assert!(
                config_from_pairs(&[
                    ("POWERGATE_MODE".into(), "off".into()),
                    ("CHANNELS_JSON".into(), bad.into()),
                    ("MODEL_VISION".into(), "vis:vl".into()),
                ])
                .is_err(),
                "{bad}"
            );
        }
    }

    #[test]
    fn rejects_non_loopback_bind_and_out_of_range_quality_rank() {
        for bad_bind in ["0.0.0.0", "::", "192.0.2.10", "example.com"] {
            assert!(
                config_from_pairs(&[
                    ("POWERGATE_MODE".into(), "off".into()),
                    ("POWERGATE_BIND".into(), bad_bind.into()),
                ])
                .is_err(),
                "bind={bad_bind}"
            );
        }
        for ok_bind in ["127.0.0.1", "127.0.0.2", "::1", "localhost"] {
            assert!(
                config_from_pairs(&[
                    ("POWERGATE_MODE".into(), "off".into()),
                    ("POWERGATE_BIND".into(), ok_bind.into()),
                ])
                .is_ok(),
                "bind={ok_bind}"
            );
        }
        let channels = r#"{"text":{"base":"http://127.0.0.1:8090/v1","capability":"text","draw_w":20.0,"max_inflight":1,"models":["m"]}}"#;
        let overflow_rank = format!(
            r#"{{"aliases":{{"code":[{{"model":"text:m","quality_rank":{}}}]}}}}"#,
            i64::from(i32::MAX) + 1
        );
        assert!(config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.into()),
            ("MODEL_SMALL".into(), "text:m".into()),
            ("MODEL_LARGE".into(), "text:m".into()),
            ("MODEL_POOLS_JSON".into(), overflow_rank),
        ])
        .is_err());
    }
}
