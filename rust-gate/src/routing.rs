//! Pure model selection for Powergate routing.
//!
//! Request plus verdict in, one Route out. No sockets, no clock.

use crate::config::{Channel, GateConfig};
use crate::policy::{Decision, Signals};
use serde_json::{json, Map, Value};

pub const TIER_RANK_SMALL: u8 = 1;
pub const TIER_RANK_LARGE: u8 = 2;
pub const SMALL_ROUTE: &str = "fluxibri-small";
pub const AUTO_ROUTE: &str = "agent";
pub const SWARM_ROUTE: &str = "swarm";
pub const CHAT_COMPLETIONS_PATH: &str = "/v1/chat/completions";
pub const MODEL3D_TASK: &str = "model3d";
pub const IMAGE_PATHS: &[&str] = &[
    "/v1/images/generations",
    "/v1/images/edits",
    "/v1/images/sprite-sheet",
];

pub fn is_image_path(path: &str) -> bool {
    IMAGE_PATHS.contains(&path)
}

#[derive(Clone, Debug)]
pub struct Route {
    pub capability: String,
    pub requested: String,
    pub decision: Option<Decision>,
    pub channel: Option<Channel>,
    pub served_model: String,
    pub named_note: String,
    pub required_tier: String,
    pub refused: bool,
    pub stale: bool,
    pub status: u16,
    pub error_type: String,
    pub error_message: String,
    pub retry_after_s: u32,
    pub pool: String,
    pub pool_peer: bool,
    pub quality_rank: Option<i32>,
    pub candidate_count: Option<usize>,
    pub rejected: Option<Vec<String>>,
    pub warm: Option<bool>,
    pub score: Option<String>,
}

impl Default for Route {
    fn default() -> Self {
        Route {
            capability: String::new(),
            requested: String::new(),
            decision: None,
            channel: None,
            served_model: String::new(),
            named_note: String::new(),
            required_tier: String::new(),
            refused: false,
            stale: false,
            status: 200,
            error_type: String::new(),
            error_message: String::new(),
            retry_after_s: 0,
            pool: String::new(),
            pool_peer: false,
            quality_rank: None,
            candidate_count: None,
            rejected: None,
            warm: None,
            score: None,
        }
    }
}

impl Route {
    pub fn channel_name(&self) -> Option<&str> {
        self.channel.as_ref().map(|channel| channel.name.as_str())
    }

    /// Apply selected worker defaults and the actual completion grant.
    pub fn upstream_payload(&self, request: &Value) -> Value {
        let mut payload = request.as_object().cloned().unwrap_or_default();
        payload.insert("model".into(), Value::String(self.served_model.clone()));
        if let Some(channel) = &self.channel {
            if let Some(tool) = forced_single_tool(Some(request)) {
                if let Some(fields) = channel
                    .forced_tool_params
                    .as_ref()
                    .and_then(|params| params.get(&tool))
                    .and_then(Value::as_object)
                {
                    for (key, value) in fields {
                        payload.entry(key.clone()).or_insert_with(|| value.clone());
                    }
                }
            }
            if let Some(params) = &channel.params {
                for (key, value) in params {
                    payload.entry(key.clone()).or_insert_with(|| value.clone());
                }
            }
        }
        if let Some(decision) = &self.decision {
            if decision.max_tokens > 0 {
                let removed = payload.remove("max_completion_tokens");
                let mut limits: Vec<i64> = Vec::new();
                if let Some(number) = removed.as_ref().and_then(Value::as_i64) {
                    if number > 0 {
                        limits.push(number);
                    }
                }
                if let Some(number) = payload.get("max_tokens").and_then(Value::as_i64) {
                    if number > 0 {
                        limits.push(number);
                    }
                }
                let mut cap = i64::from(decision.max_tokens);
                for limit in limits {
                    cap = cap.min(limit);
                }
                payload.insert("max_tokens".into(), json!(cap));
            }
        }
        Value::Object(payload)
    }

    pub fn log_fields(&self) -> Value {
        let decision = self.decision.as_ref();
        let reason = if self.status >= 400 && !self.refused {
            Value::String(self.error_message.clone())
        } else if let Some(decision) = decision {
            Value::String(decision.reason.clone())
        } else {
            Value::String("gating bypassed".into())
        };
        let mut fields = json!({
            "capability": self.capability,
            "requested": if self.requested.is_empty() { "-" } else { self.requested.as_str() },
            "model": if !self.served_model.is_empty() {
                self.served_model.clone()
            } else if let Some(decision) = decision {
                decision.model.clone()
            } else {
                "-".to_string()
            },
            "channel": self.channel_name(),
            "tier": decision.map_or_else(|| "-".to_string(), |value| value.tier.clone()),
            "required": if self.required_tier.is_empty() { None } else { Some(self.required_tier.clone()) },
            "allowed": self.status < 400,
            "surplus_w": decision.map(|value| value.surplus_w),
            "reason": reason,
            "retry_after_s": if self.status >= 400 { Some(self.retry_after_s) } else { None },
            "named": if self.named_note.is_empty() { None } else { Some(self.named_note.clone()) },
            "pool": if self.pool.is_empty() { None } else { Some(self.pool.clone()) },
            "pool_peer": if self.pool_peer { Some(true) } else { None },
        });
        if let Value::Object(ref mut map) = fields {
            if let Some(count) = self.candidate_count {
                map.insert("candidate_count".into(), json!(count));
            }
            if let Some(rejected) = self.rejected.as_ref().filter(|items| !items.is_empty()) {
                map.insert("rejected".into(), Value::String(rejected.join(",")));
            }
            if let Some(warm) = self.warm {
                map.insert("warm".into(), Value::Bool(warm));
            }
            if let Some(score) = self.score.as_ref().filter(|text| !text.is_empty()) {
                map.insert("score".into(), Value::String(score.clone()));
            }
        }
        fields
    }
}

pub fn image_parts(payload: Option<&Value>) -> usize {
    let Some(map) = payload.and_then(Value::as_object) else {
        return 0;
    };
    let Some(messages) = map.get("messages").and_then(Value::as_array) else {
        return 0;
    };
    messages
        .iter()
        .filter_map(Value::as_object)
        .map(|message| match message.get("content") {
            Some(Value::Array(parts)) => parts
                .iter()
                .filter(|part| part.as_object().is_some_and(|part| part.contains_key("image_url")))
                .count(),
            _ => 0,
        })
        .sum()
}

pub fn granted_watts(settings: &GateConfig, decision: &Decision) -> f64 {
    let model = match decision.tier.as_str() {
        "small" => settings.models.small.as_str(),
        "large" => settings.models.large.as_str(),
        _ => "",
    };
    if model.is_empty() {
        return 0.0;
    }
    settings
        .route_for(model)
        .and_then(|(name, _)| settings.channels.get(&name))
        .map(|channel| channel.draw_w)
        .unwrap_or(0.0)
}

pub fn fits_watts(channel: &Channel, limit: f64) -> bool {
    if limit == 0.0 {
        return true;
    }
    if channel.draw_w == 0.0 {
        return false;
    }
    channel.draw_w <= limit
}

pub fn keep_named(
    decision: &Decision,
    model: &str,
    want: &str,
    settings: &GateConfig,
) -> (Decision, String) {
    if !decision.allowed || model.is_empty() || !settings.routes_model(model) {
        return (decision.clone(), String::new());
    }
    let Some((named_name, _)) = settings.route_for(model) else {
        return (decision.clone(), String::new());
    };
    let Some(named) = settings.channels.get(&named_name) else {
        return (decision.clone(), String::new());
    };
    if named.capability != want {
        return (decision.clone(), String::new());
    }
    let Some(granted) = settings
        .route_for(&decision.model)
        .and_then(|(name, _)| settings.channels.get(&name))
    else {
        return (decision.clone(), String::new());
    };
    if !fits_watts(named, granted.draw_w) {
        if granted.draw_w > 0.0 && named.draw_w == 0.0 {
            return (decision.clone(), "named channel has no measured draw".into());
        }
        return (
            decision.clone(),
            "named channel above the granted watts".into(),
        );
    }
    let mut updated = decision.clone();
    updated.model = model.to_string();
    (updated, "named model kept".into())
}

fn member_meets_floor(member: &crate::config::PoolMember, required_tier: &str) -> bool {
    !(required_tier == "large" && member.floor == "small")
}

fn member_supports_request(
    settings: &GateConfig,
    member: &crate::config::PoolMember,
    payload: Option<&Value>,
    path: &str,
    required_tier: &str,
) -> bool {
    if !member_meets_floor(member, required_tier) {
        return false;
    }
    let tool = forced_single_tool(payload);
    if !member.tools.is_empty() && !tool.as_ref().is_some_and(|value| member.tools.contains(value)) {
        return false;
    }
    let Some((name, served)) = settings.route_for(&member.model) else {
        return false;
    };
    let Some(channel) = settings.channels.get(&name) else {
        return false;
    };
    supports_chat(settings, channel, &served, payload, path)
}

fn alias_decision(
    decision: &Decision,
    alias: &crate::config::ModelAlias,
    settings: &GateConfig,
    payload: Option<&Value>,
    path: &str,
    required_tier: &str,
) -> (Decision, String, Option<i32>, bool) {
    let mut any_chat_match = false;
    for member in &alias.members {
        if member_supports_request(settings, member, payload, path, "") {
            any_chat_match = true;
        }
        if member_supports_request(settings, member, payload, path, required_tier) {
            let mut updated = decision.clone();
            updated.model = member.model.clone();
            return (
                updated,
                format!("alias {}: {}", alias.name, member.model),
                member.quality_rank,
                true,
            );
        }
    }
    if required_tier == "large" && any_chat_match {
        return (
            decision.clone(),
            "no alias worker meets the large tier".into(),
            None,
            false,
        );
    }
    (decision.clone(), "no alias worker".into(), None, false)
}

fn swarm_decision(
    decision: &Decision,
    settings: &GateConfig,
    payload: Option<&Value>,
    path: &str,
    required_tier: &str,
) -> (Decision, String, Option<i32>, bool) {
    let mut any_chat_match = false;
    for member in settings.swarm_members() {
        if member_supports_request(settings, &member, payload, path, "") {
            any_chat_match = true;
        }
        if member_supports_request(settings, &member, payload, path, required_tier) {
            let mut updated = decision.clone();
            updated.model = member.model.clone();
            return (
                updated,
                format!("swarm: {}", member.model),
                member.quality_rank,
                true,
            );
        }
    }
    if required_tier == "large" && any_chat_match {
        return (
            decision.clone(),
            "no swarm worker meets the large tier".into(),
            None,
            false,
        );
    }
    (decision.clone(), "no swarm worker".into(), None, false)
}

pub fn forced_single_tool(payload: Option<&Value>) -> Option<String> {
    let payload = payload?.as_object()?;
    let choice = payload.get("tool_choice")?.as_object()?;
    if choice.get("type").and_then(Value::as_str) != Some("function") {
        return None;
    }
    let function = choice.get("function")?.as_object()?;
    let name = function.get("name")?.as_str()?;
    let offered = payload.get("tools")?.as_array()?;
    if offered.len() != 1 {
        return None;
    }
    let item = offered[0].as_object()?;
    let offered_function = item.get("function")?.as_object()?;
    if item.get("type").and_then(Value::as_str) == Some("function")
        && offered_function.get("name").and_then(Value::as_str) == Some(name)
    {
        Some(name.to_string())
    } else {
        None
    }
}

fn plain_chat(payload: &Map<String, Value>) -> bool {
    for field in [
        "tools",
        "tool_choice",
        "parallel_tool_calls",
        "functions",
        "function_call",
        "audio",
        "web_search_options",
    ] {
        if payload.contains_key(field) {
            return false;
        }
    }
    if let Some(modalities) = payload.get("modalities") {
        if modalities != &json!(["text"]) {
            return false;
        }
    }
    let Some(messages) = payload.get("messages").and_then(Value::as_array) else {
        return false;
    };
    if messages.is_empty() {
        return false;
    }
    for message in messages {
        let Some(message) = message.as_object() else {
            return false;
        };
        if !matches!(
            message.get("role").and_then(Value::as_str),
            Some("system" | "developer" | "user" | "assistant")
        ) {
            return false;
        }
        for field in ["tool_calls", "tool_call_id", "function_call", "audio"] {
            if message.contains_key(field) {
                return false;
            }
        }
        match message.get("content") {
            Some(Value::String(_)) => {}
            Some(Value::Array(parts)) => {
                if !parts.iter().all(|part| {
                    part.as_object().is_some_and(|part| {
                        part.get("type").and_then(Value::as_str) == Some("text")
                            && part.get("text").is_some_and(Value::is_string)
                    })
                }) {
                    return false;
                }
            }
            _ => return false,
        }
    }
    true
}

fn supports_chat(
    settings: &GateConfig,
    channel: &Channel,
    served: &str,
    payload: Option<&Value>,
    path: &str,
) -> bool {
    let restricted = channel.text_only()
        || settings
            .model_pools
            .small
            .iter()
            .chain(settings.model_pools.large.iter())
            .chain(
                settings
                    .model_pools
                    .aliases
                    .values()
                    .flat_map(|alias| alias.members.iter()),
            )
            .any(|member| {
                member.text_only
                    && settings.route_for(&member.model)
                        == Some((channel.name.clone(), served.to_string()))
            });
    if !restricted {
        return true;
    }
    if path != CHAT_COMPLETIONS_PATH {
        return false;
    }
    let Some(payload) = payload.and_then(Value::as_object) else {
        return false;
    };
    let mut merged = Map::new();
    if let Some(params) = &channel.params {
        for (key, value) in params {
            merged.insert(key.clone(), value.clone());
        }
    }
    for (key, value) in payload {
        merged.insert(key.clone(), value.clone());
    }
    plain_chat(&merged)
}

fn unsupported_chat(capability: &str, requested: &str) -> Route {
    Route {
        capability: capability.to_string(),
        requested: requested.to_string(),
        status: 400,
        error_type: "unsupported_capability".into(),
        error_message: "the selected worker accepts plain text chat without tools or other media".into(),
        ..Default::default()
    }
}

pub fn eligible_peers(
    settings: &GateConfig,
    pool: &str,
    payload: Option<&Value>,
    path: &str,
    exclude_channel: &str,
    max_draw_w: f64,
) -> Vec<crate::config::PoolMember> {
    eligible_peers_for_tier(settings, pool, payload, path, exclude_channel, max_draw_w, "")
}

pub fn eligible_peers_for_tier(
    settings: &GateConfig,
    pool: &str,
    payload: Option<&Value>,
    path: &str,
    exclude_channel: &str,
    _max_draw_w: f64,
    required_tier: &str,
) -> Vec<crate::config::PoolMember> {
    let swarm_owned = if pool == SWARM_ROUTE {
        settings.swarm_members()
    } else {
        Vec::new()
    };
    let members: Vec<crate::config::PoolMember> = if let Some(alias) = settings.model_pools.aliases.get(pool) {
        alias.members.clone()
    } else if pool == SWARM_ROUTE {
        swarm_owned
    } else if pool == "small" {
        settings.model_pools.small.clone()
    } else if pool == "large" {
        settings.model_pools.large.clone()
    } else {
        Vec::new()
    };
    if members.is_empty() || payload.and_then(Value::as_object).is_none() {
        return Vec::new();
    }
    let mut eligible = Vec::new();
    for member in &members {
        let Some((name, _)) = settings.route_for(&member.model) else {
            continue;
        };
        if name == exclude_channel {
            continue;
        }
        if member_supports_request(settings, member, payload, path, required_tier) {
            eligible.push(member.clone());
        }
    }
    eligible
}

pub fn pool_routes(route: &Route, payload: Option<&Value>, settings: &GateConfig, path: &str) -> Vec<Route> {
    let mut candidates = vec![route.clone()];
    let Some(channel) = route.channel.as_ref() else {
        return candidates;
    };
    for member in eligible_peers_for_tier(
        settings,
        &route.pool,
        payload,
        path,
        &channel.name,
        0.0,
        &route.required_tier,
    ) {
        if let Some((channel_name, model)) = settings.route_for(&member.model) {
            if let Some(channel) = settings.channels.get(&channel_name) {
                let mut peer = route.clone();
                peer.channel = Some(channel.clone());
                peer.served_model = model;
                if let Some(decision) = &route.decision {
                    let mut updated = decision.clone();
                    updated.model = member.model.clone();
                    peer.decision = Some(updated);
                }
                peer.named_note.clear();
                peer.pool_peer = true;
                peer.quality_rank = member.quality_rank;
                candidates.push(peer);
            }
        }
    }
    candidates
}

#[allow(clippy::too_many_arguments)]
pub fn select_route(
    payload: Option<&Value>,
    job_class: &str,
    metered: bool,
    settings: &GateConfig,
    signals: Option<&Signals>,
    stale: bool,
    required_tier: &str,
    path: &str,
    task: Option<&str>,
) -> Route {
    let requested = payload
        .and_then(Value::as_object)
        .and_then(|object| object.get("model"))
        .and_then(Value::as_str)
        .unwrap_or("")
        .to_string();
    if let Some(task) = task {
        if task != MODEL3D_TASK || path != CHAT_COMPLETIONS_PATH {
            return Route {
                capability: "text".into(),
                requested,
                status: 400,
                error_type: "bad_request".into(),
                error_message: "X-Fluxibri-Task is only supported for model3d chat completions".into(),
                ..Default::default()
            };
        }
        return select_model3d_route(settings, &requested, job_class, metered, signals, stale);
    }
    if is_image_path(path) {
        return select_image_route(settings, &requested, job_class, metered, signals, stale);
    }
    let images = image_parts(payload);
    let capability = if images > 0 { "vision" } else { "text" };
    let required = required_tier.trim().to_lowercase();
    if !required.is_empty() && required != "small" && required != "large" {
        return Route {
            capability: capability.into(),
            requested,
            status: 400,
            error_type: "bad_request".into(),
            error_message: "X-Required-Tier must be small or large".into(),
            ..Default::default()
        };
    }
    let signals_value = signals.cloned().unwrap_or_default();

    if !requested.is_empty() {
        if let Some((channel_name, requested_model)) = settings.route_for(&requested) {
            if let Some(requested_channel) = settings.channels.get(&channel_name) {
                let specialist = requested_channel.capability == MODEL3D_TASK
                    || settings.channels.values().any(|channel| {
                        channel.capability == MODEL3D_TASK && channel.models.contains(&requested)
                    });
                if specialist {
                    return Route {
                        capability: capability.into(),
                        requested,
                        status: 400,
                        error_type: "bad_request".into(),
                        error_message: "model3d requires X-Fluxibri-Task and an explicit channel:model".into(),
                        ..Default::default()
                    };
                }
                if requested_channel.capability == "image" {
                    return Route {
                        capability: capability.into(),
                        requested,
                        status: 400,
                        error_type: "bad_request".into(),
                        error_message: "use an image endpoint for this model".into(),
                        ..Default::default()
                    };
                }
                if requested_channel.capability == "voice" {
                    return Route {
                        capability: "text".into(),
                        requested,
                        status: 400,
                        error_type: "session".into(),
                        error_message:
                            "voice is a session, not a request: POST /v1/session first".into(),
                        ..Default::default()
                    };
                }
                if settings.routes_model(&requested)
                    && path != "/v1/models"
                    && !supports_chat(settings, requested_channel, &requested_model, payload, path)
                {
                    return unsupported_chat(capability, &requested);
                }
            }
        }
    }

    if capability != "vision"
        && !settings.voice_model.is_empty()
        && requested == settings.voice_model
    {
        return Route {
            capability: "text".into(),
            requested,
            status: 400,
            error_type: "session".into(),
            error_message: "voice is a session, not a request: POST /v1/session first".into(),
            ..Default::default()
        };
    }

    if capability == "vision" && settings.vision_model.is_empty() {
        return Route {
            capability: capability.into(),
            requested,
            status: 503,
            error_type: "power_budget".into(),
            error_message: "vision request but no MODEL_VISION channel".into(),
            retry_after_s: 3600,
            ..Default::default()
        };
    }

    if !metered {
        let mut model = requested.clone();
        let mut pool = String::new();
        let mut quality_rank = None;
        if let Some(alias) = settings.model_pools.aliases.get(&requested) {
            let chosen = alias
                .members
                .iter()
                .find(|member| member_supports_request(settings, member, payload, path, &required));
            if let Some(member) = chosen {
                pool = requested.clone();
                model = member.model.clone();
                quality_rank = member.quality_rank;
            } else if required == "large" {
                model = settings.models.large.clone();
            } else {
                pool = requested.clone();
                model = alias
                    .members
                    .first()
                    .map(|member| member.model.clone())
                    .unwrap_or_else(|| requested.clone());
            }
        } else if requested == SWARM_ROUTE && capability == "text" {
            let swarm = settings.swarm_members();
            let chosen = swarm
                .iter()
                .find(|member| member_supports_request(settings, member, payload, path, &required));
            if let Some(member) = chosen {
                pool = SWARM_ROUTE.into();
                model = member.model.clone();
                quality_rank = member.quality_rank;
            } else if required == "large" {
                model = settings.models.large.clone();
            } else {
                pool = SWARM_ROUTE.into();
                model = swarm
                    .first()
                    .map(|member| member.model.clone())
                    .unwrap_or_else(|| settings.models.large.clone());
            }
        } else if capability == "vision"
            && settings
                .route_for(&model)
                .and_then(|(name, _)| settings.channels.get(&name))
                .is_none_or(|channel| channel.capability != "vision")
        {
            model = settings.vision_model.clone();
        } else if (requested == AUTO_ROUTE || requested == SMALL_ROUTE) && capability == "text" {
            pool = if requested == SMALL_ROUTE && required != "large" {
                "small".into()
            } else {
                "large".into()
            };
            model = if pool == "small" {
                settings.models.small.clone()
            } else {
                settings.models.large.clone()
            };
        }
        let (channel, served) = if !model.is_empty() {
            match settings.route_for(&model) {
                Some((name, served)) => match settings.channels.get(&name) {
                    Some(channel) => (Some(channel.clone()), served),
                    None => (None, String::new()),
                },
                None => (settings.default_channel().cloned(), model.clone()),
            }
        } else {
            (settings.default_channel().cloned(), model.clone())
        };
        let supports = if path == "/v1/models" {
            channel.is_some()
        } else {
            match &channel {
                Some(channel) => supports_chat(settings, channel, &served, payload, path),
                None => false,
            }
        };
        if !supports {
            return unsupported_chat(capability, &requested);
        }
        return Route {
            capability: capability.into(),
            requested,
            decision: None,
            channel,
            served_model: served,
            required_tier: required,
            pool,
            quality_rank,
            ..Default::default()
        };
    }

    let mut pool = String::new();
    let mut note = String::new();
    let mut quality_rank = None;
    let decision = if capability == "vision" {
        let decision = settings.policy.decide_vision(&signals_value, &settings.vision_model);
        let (decision, named) = keep_named(&decision, &requested, "vision", settings);
        note = named;
        decision
    } else {
        if !settings.voice_model.is_empty() && requested == settings.voice_model {
            return Route {
                capability: "text".into(),
                requested,
                status: 400,
                error_type: "session".into(),
                error_message: "voice is a session, not a request: POST /v1/session first".into(),
                ..Default::default()
            };
        }
        let mut decision = settings.policy.decide_with_models(&signals_value, job_class, &settings.models);
        if let Some(alias) = settings.model_pools.aliases.get(&requested) {
            let (updated, named, member_rank, matched) =
                alias_decision(&decision, alias, settings, payload, path, &required);
            decision = updated;
            note = named;
            quality_rank = member_rank;
            if matched {
                pool = requested.clone();
            }
        } else if requested == SWARM_ROUTE {
            let (updated, named, member_rank, matched) =
                swarm_decision(&decision, settings, payload, path, &required);
            decision = updated;
            note = named;
            quality_rank = member_rank;
            if matched {
                pool = SWARM_ROUTE.into();
            }
        } else if requested.is_empty() || requested == AUTO_ROUTE || requested == SMALL_ROUTE {
            pool = decision.tier.clone();
        }
        if required == "large" {
            let mut qualified: Vec<(String, String)> = Vec::new();
            if let Some((name, served)) = settings.route_for(&settings.models.large) {
                qualified.push((name, served));
            }
            for member in eligible_peers_for_tier(settings, "large", payload, path, "", 0.0, "large") {
                if let Some(target) = settings.route_for(&member.model) {
                    qualified.push(target);
                }
            }
            let named_route = settings.route_for(&requested);
            if settings.routes_model(&requested)
                && named_route.as_ref().is_some_and(|named| {
                    qualified.iter().all(|model| model != named)
                })
            {
                note = "named model does not meet the large tier".into();
            } else {
                let (updated, named) = keep_named(&decision, &requested, "text", settings);
                decision = updated;
                if !named.is_empty() {
                    note = named;
                }
            }
        } else if requested == SMALL_ROUTE {
            let (updated, named) = keep_named(&decision, &settings.models.small, "text", settings);
            decision = updated;
            if !named.is_empty() {
                note = named;
            }
            if note == "named model kept" {
                pool = "small".into();
                decision.max_tokens = settings.policy.small_max_tokens;
                note = "configured small model preferred".into();
            }
        } else {
            let (updated, named) = keep_named(&decision, &requested, "text", settings);
            decision = updated;
            if !named.is_empty() {
                note = named;
            }
        }
        decision
    };
    let decision = settings.policy.with_signal_freshness(&decision, stale);
    if !decision.allowed {
        return Route {
            capability: capability.into(),
            requested,
            decision: Some(decision.clone()),
            required_tier: required,
            refused: true,
            stale,
            status: 503,
            retry_after_s: decision.retry_after_s,
            ..Default::default()
        };
    }
    let rank = |tier: &str| match tier {
        "small" => TIER_RANK_SMALL,
        "large" => TIER_RANK_LARGE,
        _ => 0,
    };
    if metered && !required.is_empty() && capability == "text" && rank(&required) > rank(&decision.tier) {
        let wait = if decision.retry_after_s > 0 {
            decision.retry_after_s
        } else {
            settings.policy.retry_after(job_class)
        };
        return Route {
            capability: capability.into(),
            requested,
            decision: Some(decision.clone()),
            required_tier: required.clone(),
            status: 503,
            error_type: "power_budget".into(),
            error_message: format!(
                "required tier {} not granted (tier {}): {}",
                required, decision.tier, decision.reason
            ),
            retry_after_s: wait,
            ..Default::default()
        };
    }
    let Some((channel_name, served)) = settings.route_for(&decision.model) else {
        return unsupported_chat(capability, &requested);
    };
    let Some(channel) = settings.channels.get(&channel_name) else {
        return unsupported_chat(capability, &requested);
    };
    if !supports_chat(settings, channel, &served, payload, path) {
        return unsupported_chat(capability, &requested);
    }
    Route {
        capability: capability.into(),
        requested,
        decision: Some(decision),
        channel: Some(channel.clone()),
        served_model: served,
        named_note: note,
        required_tier: required,
        pool,
        quality_rank,
        ..Default::default()
    }
}

pub fn select_model3d_route(
    settings: &GateConfig,
    requested: &str,
    job_class: &str,
    metered: bool,
    signals: Option<&Signals>,
    stale: bool,
) -> Route {
    if job_class != "background" || !metered {
        return Route {
            capability: MODEL3D_TASK.into(),
            requested: requested.into(),
            status: 400,
            error_type: "bad_request".into(),
            error_message: "model3d requires a gated background request".into(),
            ..Default::default()
        };
    }
    let Some((name, model)) = requested.split_once(':') else {
        return Route {
            capability: MODEL3D_TASK.into(),
            requested: requested.into(),
            status: 400,
            error_type: "bad_request".into(),
            error_message: "model3d requires an explicit channel:model".into(),
            ..Default::default()
        };
    };
    if name.is_empty() || model.is_empty() {
        return Route {
            capability: MODEL3D_TASK.into(),
            requested: requested.into(),
            status: 400,
            error_type: "bad_request".into(),
            error_message: "model3d requires an explicit channel:model".into(),
            ..Default::default()
        };
    }
    let Some(channel) = settings.channels.get(name) else {
        return Route {
            capability: MODEL3D_TASK.into(),
            requested: requested.into(),
            status: 503,
            error_type: "model3d_unavailable".into(),
            error_message: "the requested model3d worker is unavailable".into(),
            retry_after_s: settings.policy.retry_after(job_class),
            ..Default::default()
        };
    };
    if channel.capability != MODEL3D_TASK || !channel.models.iter().any(|item| item == model) {
        return Route {
            capability: MODEL3D_TASK.into(),
            requested: requested.into(),
            status: 503,
            error_type: "model3d_unavailable".into(),
            error_message: "the requested model3d worker is unavailable".into(),
            retry_after_s: settings.policy.retry_after(job_class),
            ..Default::default()
        };
    }
    let signals_value = signals.cloned().unwrap_or_default();
    let mut decision = settings.policy.decide_with_models(&signals_value, job_class, &settings.models);
    decision.model = requested.to_string();
    let decision = settings.policy.with_signal_freshness(&decision, stale);
    if !decision.allowed {
        let retry = decision.retry_after_s;
        return Route {
            capability: MODEL3D_TASK.into(),
            requested: requested.into(),
            decision: Some(decision),
            status: 503,
            refused: true,
            stale,
            retry_after_s: retry,
            ..Default::default()
        };
    }
    let mut decision = decision;
    decision.max_tokens = settings.policy.model3d_max_tokens;
    Route {
        capability: MODEL3D_TASK.into(),
        requested: requested.into(),
        decision: Some(decision),
        channel: Some(channel.clone()),
        served_model: model.to_string(),
        ..Default::default()
    }
}

pub fn select_image_route(
    settings: &GateConfig,
    requested: &str,
    job_class: &str,
    metered: bool,
    signals: Option<&Signals>,
    stale: bool,
) -> Route {
    let mut selected: Option<(&Channel, String)> = None;
    if !requested.is_empty() {
        let (prefix, wanted) = match requested.split_once(':') {
            Some((name, bare)) => (Some(name), bare),
            None => (None, requested),
        };
        if let Some(name) = prefix {
            if let Some(candidate) = settings.channels.get(name) {
                if candidate.capability == "image" && candidate.models.iter().any(|model| model == wanted) {
                    selected = Some((candidate, wanted.to_string()));
                }
            }
        }
        if selected.is_none() && prefix.is_none() {
            if let Some(candidate) = settings
                .channels
                .values()
                .find(|candidate| candidate.capability == "image" && candidate.models.iter().any(|model| model == wanted))
            {
                selected = Some((candidate, wanted.to_string()));
            }
        }
        if selected.is_none() {
            return Route {
                capability: "image".into(),
                requested: requested.into(),
                status: 400,
                error_type: "bad_request".into(),
                error_message: "the requested image model is unavailable".into(),
                ..Default::default()
            };
        }
    }
    if selected.is_none() {
        if let Some(channel) = settings.channel_for_capability("image") {
            if let Some(model) = channel.models.first() {
                selected = Some((channel, model.clone()));
            } else {
                selected = Some((channel, String::new()));
            }
        }
    }
    let Some((channel, model)) = selected else {
        return Route {
            capability: "image".into(),
            requested: requested.into(),
            status: 503,
            error_type: "image_unavailable".into(),
            error_message: "no local image worker is configured".into(),
            ..Default::default()
        };
    };
    if model.is_empty() || !channel.models.iter().any(|item| item == &model) {
        return Route {
            capability: "image".into(),
            requested: requested.into(),
            status: 400,
            error_type: "bad_request".into(),
            error_message: "the requested image model is unavailable".into(),
            ..Default::default()
        };
    }
    let mut decision = None;
    if metered {
        let signals_value = signals.cloned().unwrap_or_default();
        let decided = settings.policy.decide_image(&signals_value, &model, channel.draw_w, job_class);
        let decided = settings.policy.with_signal_freshness(&decided, stale);
        if !decided.allowed {
            let retry = decided.retry_after_s;
            return Route {
                capability: "image".into(),
                requested: requested.into(),
                decision: Some(decided),
                status: 503,
                refused: true,
                stale,
                retry_after_s: retry,
                ..Default::default()
            };
        }
        decision = Some(decided);
    }
    Route {
        capability: "image".into(),
        requested: requested.into(),
        decision,
        channel: Some(channel.clone()),
        served_model: model,
        ..Default::default()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::config_from_pairs;
    use serde_json::json;

    fn settings(extra: &[(&str, &str)]) -> GateConfig {
        let channels = json!({
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "draw_w": 35.0},
            "vision": {"base": "http://127.0.0.1:8090/v1", "capability": "vision", "draw_w": 35.0},
            "small": {"base": "http://127.0.0.1:8080/v1", "capability": "text", "models": ["tiny"], "draw_w": 15.0},
            "dear": {"base": "http://127.0.0.1:8087/v1", "capability": "text", "models": ["big"], "draw_w": 40.0},
            "voice": {"base": "http://127.0.0.1:8085", "capability": "voice"},
            "dust": {"base": "http://127.0.0.1:8096/v1", "capability": "model3d", "models": ["dust-9b"], "draw_w": 35.0, "max_inflight": 1}
        })
        .to_string();
        let mut pairs = vec![
            ("POWERGATE_MODE".into(), "on".into()),
            ("ENERGY_ENDPOINT".into(), "http://127.0.0.1:9100/energy".into()),
            ("MODEL_SMALL".into(), "small:tiny".into()),
            ("MODEL_LARGE".into(), "large-model".into()),
            ("MODEL_VISION".into(), "vision:vl".into()),
            ("MODEL_VOICE".into(), "voice:chain".into()),
            ("CHANNELS_JSON".into(), channels),
        ];
        for (key, value) in extra {
            pairs.retain(|(existing, _)| existing != key);
            pairs.push(((*key).into(), (*value).into()));
        }
        config_from_pairs(&pairs).unwrap()
    }

    fn sunny() -> Signals {
        Signals {
            pv_w: 1000.0,
            load_w: 100.0,
            battery_soc: 50.0,
            ..Default::default()
        }
    }

    fn dark() -> Signals {
        Signals {
            pv_w: 0.0,
            load_w: 120.0,
            battery_soc: 10.0,
            ..Default::default()
        }
    }

    #[allow(clippy::too_many_arguments)]
    fn route(
        payload: &Value,
        metered: bool,
        signals: &Signals,
        job_class: &str,
        required: &str,
        task: Option<&str>,
        path: &str,
        extra: &[(&str, &str)],
    ) -> Route {
        let settings = settings(extra);
        select_route(
            Some(payload),
            job_class,
            metered,
            &settings,
            Some(signals),
            false,
            required,
            path,
            task,
        )
    }

    #[test]
    fn test_is_image_path() {
        assert!(is_image_path("/v1/images/generations"));
        assert!(!is_image_path("/v1/chat/completions"));
    }

    #[test]
    fn text_and_named_routing_match_python_cases() {
        let payload = json!({"model": "", "messages": []});
        let result = route(&payload, true, &sunny(), "interactive", "", None, CHAT_COMPLETIONS_PATH, &[]);
        assert_eq!(result.status, 200);
        assert_eq!(result.capability, "text");
        assert_eq!(result.decision.as_ref().unwrap().tier, "large");
        assert_eq!(result.served_model, "large-model");
        assert_eq!(result.channel_name(), Some("text"));

        let cheap = route(&json!({"model": "tiny"}), true, &sunny(), "interactive", "", None, CHAT_COMPLETIONS_PATH, &[]);
        assert_eq!(cheap.channel_name(), Some("small"));
        assert_eq!(cheap.named_note, "named model kept");

        let expensive = route(
            &json!({"model": "big"}),
            true,
            &Signals { pv_w: 300.0, load_w: 100.0, battery_soc: 50.0, ..Default::default() },
            "interactive",
            "",
            None,
            CHAT_COMPLETIONS_PATH,
            &[],
        );
        assert_eq!(expensive.channel_name(), Some("small"));
        assert_eq!(expensive.named_note, "named channel above the granted watts");

        let dark_route = route(&json!({"model": "x"}), true, &dark(), "interactive", "", None, CHAT_COMPLETIONS_PATH, &[]);
        assert!(dark_route.refused);
        assert_eq!(dark_route.status, 503);
        assert_eq!(dark_route.retry_after_s, 300);
    }

    #[test]
    fn vision_image_model3d_and_required_tier_cases() {
        let image_payload = json!({"model": "anything", "messages": [{"role": "user", "content": [
            {"type": "image_url", "image_url": {"url": "data:image/png;base64,AAA"}}]}]});
        let vision = route(&image_payload, true, &sunny(), "interactive", "", None, CHAT_COMPLETIONS_PATH, &[]);
        assert_eq!(vision.capability, "vision");
        assert_eq!(vision.channel_name(), Some("vision"));
        assert_eq!(vision.served_model, "vl");

        let sunny_batch = Signals { pv_w: 1200.0, load_w: 100.0, battery_soc: 50.0, ..Default::default() };
        let bash = route(&json!({"model": "dust:dust-9b"}), true, &sunny_batch, "background", "", Some("model3d"), CHAT_COMPLETIONS_PATH, &[]);
        assert_eq!(bash.channel_name(), Some("dust"));
        assert_eq!(bash.served_model, "dust-9b");
        assert_eq!(bash.decision.unwrap().max_tokens, 4096);

        let required = route(&json!({"model": "tiny"}), true, &sunny(), "interactive", "large", None, CHAT_COMPLETIONS_PATH, &[]);
        assert_eq!(required.status, 200);
        assert_eq!(required.channel_name(), Some("text"));
        assert_eq!(required.named_note, "named model does not meet the large tier");

        let denied = route(
            &json!({"model": "tiny"}),
            true,
            &Signals { pv_w: 300.0, load_w: 100.0, battery_soc: 50.0, ..Default::default() },
            "interactive",
            "large",
            None,
            CHAT_COMPLETIONS_PATH,
            &[],
        );
        assert_eq!(denied.status, 503);
        assert_eq!(denied.error_type, "power_budget");
        assert!(denied.error_message.contains("required tier large"));

        let image_route = route(&json!({"model": "pixelart"}), false, &sunny(), "interactive", "", None, "/v1/images/generations", &[]);
        assert_eq!(image_route.status, 400);
    }

    #[test]
    fn pools_aliases_and_swarm_select_candidates() {
        let channels = json!({
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "models": ["large"], "draw_w": 35.0, "max_inflight": 1},
            "small": {"base": "http://127.0.0.1:8087/v1", "capability": "text", "models": ["tiny"], "draw_w": 15.0, "max_inflight": 1},
            "vision": {"base": "http://127.0.0.1:8090/v1", "capability": "vision", "draw_w": 35.0},
            "voice": {"base": "http://127.0.0.1:8085", "capability": "voice"}
        }).to_string();
        let settings = settings(&[
            ("CHANNELS_JSON", channels.as_str()),
            ("MODEL_SMALL", "text:primary"),
            ("MODEL_LARGE", "text:large"),
            ("MODEL_POOLS_JSON", r#"{"small":[{"model":"small:tiny"}],"aliases":{"fleet":[{"model":"text:large"},{"model":"small:tiny"}]}}"#),
        ]);
        let plain = json!({"model": "fluxibri-small", "messages": [{"role": "user", "content": "hi"}]});
        let result = select_route(Some(&plain), "interactive", true, &settings, Some(&sunny()), false, "", CHAT_COMPLETIONS_PATH, None);
        assert_eq!(result.status, 200);
        assert_eq!(result.pool, "small");
        let candidates = pool_routes(&result, Some(&plain), &settings, CHAT_COMPLETIONS_PATH);
        assert_eq!(candidates.len(), 2);
        assert_eq!(candidates[1].channel_name(), Some("small"));

        let alias = select_route(Some(&json!({"model": "fleet", "messages": []})), "interactive", true, &settings, Some(&sunny()), false, "", CHAT_COMPLETIONS_PATH, None);
        assert_eq!(alias.channel_name(), Some("text"));
        assert_eq!(alias.pool, "fleet");
        assert_eq!(alias.named_note, "alias fleet: text:large");
        let swarm = select_route(Some(&json!({"model": "swarm", "messages": []})), "interactive", true, &settings, Some(&sunny()), false, "", CHAT_COMPLETIONS_PATH, None);
        assert_eq!(swarm.channel_name(), Some("text"));
        assert_eq!(swarm.named_note, "swarm: text:large");
    }

    #[test]
    fn alias_floor_filtering_wider_peer_and_log_fields_match_python() {
        let channels = json!({
            "jetson": {"base": "http://127.0.0.1:8080/v1", "capability": "text", "models": ["e2b"], "draw_w": 20.0, "max_inflight": 1},
            "npu8b": {"base": "http://127.0.0.1:8098/v1", "capability": "text", "models": ["qwen3-8b"], "draw_w": 35.0, "max_inflight": 1},
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "models": ["gemma-12b"], "draw_w": 35.0, "max_inflight": 1},
            "vision": {"base": "http://127.0.0.1:8090/v1", "capability": "vision", "draw_w": 35.0},
            "voice": {"base": "http://127.0.0.1:8085", "capability": "voice"}
        }).to_string();
        let pools = json!({
            "small": [{"model": "npu8b:qwen3-8b", "quality_rank": 0}],
            "aliases": {
                "fleet": [
                    {"model": "jetson:e2b", "floor": "small", "quality_rank": 2},
                    {"model": "npu8b:qwen3-8b", "floor": "large", "quality_rank": 0},
                    {"model": "text:gemma-12b", "floor": "large", "quality_rank": 1}
                ]
            }
        }).to_string();
        let settings = settings(&[
            ("CHANNELS_JSON", channels.as_str()),
            ("MODEL_SMALL", "jetson:e2b"),
            ("MODEL_LARGE", "text:gemma-12b"),
            ("MODEL_POOLS_JSON", pools.as_str()),
        ]);
        let payload = json!({"model": "fleet", "messages": [{"role": "user", "content": "hi"}]});
        let mut route = select_route(Some(&payload), "interactive", true, &settings, Some(&sunny()), false, "large", CHAT_COMPLETIONS_PATH, None);
        assert_eq!(route.channel_name(), Some("npu8b"));
        assert_eq!(route.named_note, "alias fleet: npu8b:qwen3-8b");
        assert_eq!(route.quality_rank, Some(0));
        let candidates = pool_routes(&route, Some(&payload), &settings, CHAT_COMPLETIONS_PATH);
        let names: Vec<_> = candidates.iter().filter_map(Route::channel_name).collect();
        assert_eq!(names, vec!["npu8b", "text"]);
        assert_eq!(candidates[1].quality_rank, Some(1));

        route.candidate_count = Some(2);
        route.rejected = Some(vec!["text".into()]);
        route.warm = Some(true);
        route.score = Some("0,0,0,0,140,140,0,0".into());
        let fields = route.log_fields();
        assert_eq!(fields["candidate_count"], json!(2));
        assert_eq!(fields["rejected"], json!("text"));
        assert_eq!(fields["warm"], json!(true));
        assert_eq!(fields["score"], json!("0,0,0,0,140,140,0,0"));
    }

    #[test]
    fn voice_rejected_even_unmetered_image_prefix_does_not_fallback_and_alias_text_only_enforced() {
        let channels = json!({
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": true, "text_only": true, "models": ["gemma-12b"], "draw_w": 35.0, "max_inflight": 1},
            "vision": {"base": "http://127.0.0.1:8090/v1", "capability": "vision", "draw_w": 35.0},
            "alias-ch": {"base": "http://127.0.0.1:8091/v1", "capability": "text", "models": ["plain-m"], "draw_w": 20.0, "max_inflight": 1},
            "img-a": {"base": "http://127.0.0.1:8094/v1", "capability": "image", "models": ["flux"], "draw_w": 50.0, "max_inflight": 1},
            "img-b": {"base": "http://127.0.0.1:8096/v1", "capability": "image", "models": ["pixel"], "draw_w": 25.0, "max_inflight": 1},
            "voice": {"base": "http://127.0.0.1:8085", "capability": "voice", "draw_w": 10.0}
        }).to_string();
        let pools = json!({
            "aliases": {
                "draft": [{"model": "alias-ch:plain-m", "text_only": true}]
            }
        }).to_string();
        let cfg = settings(&[
            ("CHANNELS_JSON", channels.as_str()),
            ("MODEL_SMALL", "text:gemma-12b"),
            ("MODEL_LARGE", "text:gemma-12b"),
            ("VOICE_ALIAS", "voice:chain"),
            ("MODEL_POOLS_JSON", pools.as_str()),
        ]);

        // 1. Voice capability / voice alias is rejected even when metered=false (bypass).
        for model in ["voice:chain", "chain"] {
            let payload = json!({"model": model, "messages": [{"role": "user", "content": "hi"}]});
            let route = select_route(Some(&payload), "interactive", false, &cfg, None, false, "", CHAT_COMPLETIONS_PATH, None);
            assert_eq!(route.status, 400, "model={model}");
            assert_eq!(route.error_type, "session", "model={model}");
        }

        // 2. Explicit channel:model image prefix does not silently fall back to another image channel.
        let bad_prefix = select_image_route(&cfg, "img-b:flux", "interactive", false, None, false);
        assert_eq!(bad_prefix.status, 400);
        let good_bare = select_image_route(&cfg, "flux", "interactive", false, None, false);
        assert_eq!(good_bare.status, 200);
        assert_eq!(good_bare.channel_name(), Some("img-a"));

        // 3. Alias member `text_only: true` rejects tool-calling payloads.
        let tool_payload = json!({
            "model": "alias-ch:plain-m",
            "messages": [{"role": "user", "content": "hi"}],
            "tools": [{"type": "function", "function": {"name": "ping"}}]
        });
        let rejected = select_route(Some(&tool_payload), "interactive", false, &cfg, None, false, "", CHAT_COMPLETIONS_PATH, None);
        assert_eq!(rejected.status, 400);

        // 4. GET /v1/models bypasses supports_chat even when default channel has text_only=true.
        let models_route = select_route(None, "interactive", false, &cfg, None, false, "", "/v1/models", None);
        assert_eq!(models_route.status, 200);
        assert_eq!(models_route.channel_name(), Some("text"));

        // 5. Image allowlist rejects traversal and unknown subpaths.
        assert!(is_image_path("/v1/images/generations"));
        assert!(is_image_path("/v1/images/edits"));
        assert!(is_image_path("/v1/images/sprite-sheet"));
        assert!(!is_image_path("/v1/images/../../_fluxibri/unload"));
        assert!(!is_image_path("/v1/images/other"));
    }
}
