//! Pure data parsing, inventory extraction, fleet reordering, alias merging, and benchmark table formatting.

use crate::session;
use serde_json::{Value, json};
use std::collections::BTreeMap;

#[derive(Clone, Debug, PartialEq)]
pub(super) struct CandidateRoute {
    pub(super) route: String,
    pub(super) channel: String,
    pub(super) capability: String,
    pub(super) draw_w: Option<f64>,
    pub(super) warm: bool,
    pub(super) metadata: session::ChannelMetadata,
}

#[derive(Clone, Debug, PartialEq)]
pub(super) struct LocalPack {
    pub(super) id: String,
    #[allow(dead_code)]
    pub(super) kind: String,
    #[allow(dead_code)]
    pub(super) path: String,
    pub(super) size_gb: Option<f64>,
}

pub(super) fn parse_progress_line(line: &str) -> (Option<(u64, u64)>, &str) {
    let trimmed = line.trim();
    if let Some(rest) = trimmed.strip_prefix('[')
        && let Some((counts, tail)) = rest.split_once(']')
        && let Some((done_str, total_str)) = counts.split_once('/')
        && let (Ok(done), Ok(total)) = (
            done_str.trim().parse::<u64>(),
            total_str.trim().parse::<u64>(),
        )
    {
        return (Some((done, total)), tail.trim());
    }
    (None, trimmed)
}

fn qualify_model_route(ch_name: &str, model: &str) -> String {
    let trimmed = model.trim();
    if trimmed.is_empty() || ch_name.is_empty() || trimmed.contains(':') {
        trimmed.to_owned()
    } else {
        format!("{ch_name}:{trimmed}")
    }
}

/// Extract the advertised routes for a channel (`routes` array, falling back to `models`
/// qualified by channel name).
fn extract_channel_routes(ch: &Value) -> Vec<String> {
    if let Some(list) = ch["routes"].as_array().filter(|a| !a.is_empty()) {
        return list
            .iter()
            .filter_map(Value::as_str)
            .map(str::trim)
            .filter(|s| !s.is_empty())
            .map(str::to_owned)
            .collect();
    }
    let ch_name = ch["name"].as_str().unwrap_or("").trim();
    ch["models"]
        .as_array()
        .map(|models| {
            models
                .iter()
                .filter_map(Value::as_str)
                .map(|m| qualify_model_route(ch_name, m))
                .filter(|r| !r.is_empty())
                .collect()
        })
        .unwrap_or_default()
}

pub(super) fn channel_routes(inventory: &Value, capability_filter: Option<&str>) -> Vec<String> {
    let mut routes = Vec::new();
    let Some(channels) = inventory["channels"].as_array() else {
        return routes;
    };
    for ch in channels {
        let cap = ch["capability"].as_str().unwrap_or("");
        let matches = match capability_filter {
            Some(wanted) => cap == wanted,
            None => matches!(cap, "text" | "vision"),
        };
        if !matches {
            continue;
        }
        for r in extract_channel_routes(ch) {
            if !routes.iter().any(|existing| existing == &r) {
                routes.push(r);
            }
        }
    }
    routes
}

pub(super) fn alias_names(inventory: &Value) -> Vec<String> {
    let mut names: Vec<String> = inventory["aliases"]
        .as_object()
        .map(|obj| obj.keys().cloned().collect())
        .unwrap_or_default();
    names.sort();
    names
}

pub(super) fn candidate_routes_for_profile(inventory: &Value, profile: &str) -> Vec<CandidateRoute> {
    let mut out = Vec::new();
    let Some(channels) = inventory["channels"].as_array() else {
        return out;
    };
    let collect = |filter_cap: Option<&str>, out: &mut Vec<CandidateRoute>| {
        for ch in channels {
            let cap = ch["capability"].as_str().unwrap_or("");
            let keep = match filter_cap {
                Some(wanted) => cap == wanted,
                None => matches!(cap, "text" | "vision"),
            };
            if !keep {
                continue;
            }
            let ch_name = ch["name"].as_str().unwrap_or("").to_owned();
            let metadata = session::ChannelMetadata::from_value(ch);
            let draw_w = metadata.draw_w;
            let warm = metadata.backend_running == Some(true);
            for route in extract_channel_routes(ch) {
                if !out.iter().any(|existing: &CandidateRoute| existing.route == route) {
                    out.push(CandidateRoute {
                        route,
                        channel: ch_name.clone(),
                        capability: cap.to_owned(),
                        draw_w,
                        warm,
                        metadata: metadata.clone(),
                    });
                }
            }
        }
    };

    let preferred_cap = if profile == "vision" { "vision" } else { "text" };
    collect(Some(preferred_cap), &mut out);
    if out.is_empty() {
        collect(None, &mut out);
    }
    out
}

pub(super) fn verified_packs_for_kind(inventory: &Value, kind: &str) -> Vec<LocalPack> {
    let mut packs = Vec::new();
    let Some(list) = inventory["local_packs"].as_array() else {
        return packs;
    };
    for pack in list {
        if pack["verified_weights"] != true {
            continue;
        }
        let pack_kind = pack["kind"].as_str().unwrap_or("");
        if !kind.is_empty() && !pack_kind.eq_ignore_ascii_case(kind) {
            continue;
        }
        let Some(id) = pack["id"].as_str().map(str::trim).filter(|s| !s.is_empty()) else {
            continue;
        };
        packs.push(LocalPack {
            id: id.to_owned(),
            kind: pack_kind.to_owned(),
            path: pack["path"].as_str().unwrap_or("").to_owned(),
            size_gb: pack["size_gb"].as_f64().filter(|v| v.is_finite() && *v >= 0.0),
        });
    }
    packs
}

pub(super) fn channel_card_summary(
    channel: &Value,
) -> (String, Option<String>, String, &'static str) {
    let name = channel["name"].as_str().unwrap_or("channel");
    let capability = channel["capability"].as_str().unwrap_or("general");
    let energy_class = channel["energy_class"].as_str().unwrap_or("");
    let circuit_open = channel["circuit_open"] == true;
    let meta = session::ChannelMetadata::from_value(channel);
    let running = meta.backend_running == Some(true);
    let on_demand = meta.on_demand;

    let (dot, state_text) = if circuit_open {
        ("✕", "Circuit open")
    } else if running {
        ("●", "Warm")
    } else if on_demand {
        ("○", "Standby")
    } else {
        ("✕", "Offline")
    };

    let mut head_parts = vec![format!("{dot} {name}"), capability.to_owned()];
    if !energy_class.is_empty() {
        head_parts.push(energy_class.to_owned());
    }
    head_parts.push(state_text.to_owned());
    let title_line = head_parts.join(" · ");

    let meta_badge = meta.badge_line();

    let mut metrics = Vec::new();
    if let Some(route) = channel["routes"]
        .as_array()
        .and_then(|arr| arr.first())
        .and_then(Value::as_str)
        .filter(|s| !s.is_empty())
    {
        metrics.push(route.to_owned());
    } else if let Some(model) = channel["models"]
        .as_array()
        .and_then(|arr| arr.first())
        .and_then(Value::as_str)
        .filter(|s| !s.is_empty())
    {
        metrics.push(model.to_owned());
    }
    if let Some(draw_w) = meta.draw_w {
        metrics.push(format!("{draw_w:.0} W"));
    }
    // Keep `ctx 32k` in metrics only when declarative metadata didn't already surface it.
    if meta_badge.is_none()
        && let Some(ctx) = meta.context_window
    {
        if ctx >= 1024 && ctx.is_multiple_of(1024) {
            metrics.push(format!("ctx {}k", ctx / 1024));
        } else {
            metrics.push(format!("ctx {ctx}"));
        }
    }
    let inflight = channel["inflight"].as_u64().unwrap_or(0);
    if let Some(max_slots) = channel["max_inflight"].as_u64().filter(|m| *m > 0) {
        metrics.push(format!("{inflight}/{max_slots} slots"));
    }
    if let Some(lat) = channel["latency_ms"]
        .as_f64()
        .filter(|v| v.is_finite() && *v > 0.0)
    {
        metrics.push(format_ms(lat));
    }
    let metrics_line = if metrics.is_empty() {
        "No live metrics reported.".to_owned()
    } else {
        metrics.join(" · ")
    };

    let origin_badge = if circuit_open {
        "Circuit open"
    } else if channel["local_worker_service"]
        .as_str()
        .is_some_and(|s| !s.trim().is_empty())
    {
        "Local Mac worker"
    } else if channel["remote_deploy_hint"]
        .as_str()
        .is_some_and(|s| !s.trim().is_empty())
    {
        "Remote — deploy via CLI"
    } else {
        "Fleet worker"
    };

    (title_line, meta_badge, metrics_line, origin_badge)
}

#[cfg(test)]
fn channel_status_summary(channel: &Value) -> (String, String, &'static str) {
    let (title, _meta, metrics, origin) = channel_card_summary(channel);
    (title, metrics, origin)
}

pub(super) fn channel_specs_by_route(inventory: Option<&Value>) -> BTreeMap<String, String> {
    let mut specs = BTreeMap::new();
    let Some(channels) = inventory.and_then(|inv| inv["channels"].as_array()) else {
        return specs;
    };
    for ch in channels {
        let Some(spec) = session::ChannelMetadata::from_value(ch).badge_line() else {
            continue;
        };
        let ch_name = ch["name"].as_str().unwrap_or("").trim();
        if !ch_name.is_empty() {
            specs.entry(ch_name.to_owned()).or_insert_with(|| spec.clone());
        }
        if let Some(routes) = ch["routes"].as_array() {
            for r in routes.iter().filter_map(Value::as_str).map(str::trim) {
                if !r.is_empty() {
                    specs.insert(r.to_owned(), spec.clone());
                }
            }
        }
        if let Some(models) = ch["models"].as_array() {
            for m in models.iter().filter_map(Value::as_str) {
                let route = qualify_model_route(ch_name, m);
                if !route.is_empty() {
                    specs.entry(route).or_insert_with(|| spec.clone());
                }
            }
        }
    }
    specs
}

pub(super) fn derive_swap_alias(pack_id: &str, active_pack: &str, active_alias: &str) -> String {
    if pack_id == active_pack && !active_alias.trim().is_empty() && active_alias != "—" {
        return active_alias.trim().to_owned();
    }
    let tail = pack_id.rsplit('/').next().unwrap_or(pack_id).trim();
    let stem = tail
        .strip_suffix(".gguf")
        .or_else(|| tail.strip_suffix(".GGUF"))
        .unwrap_or(tail);
    let slug: String = stem
        .chars()
        .map(|ch| {
            if ch.is_ascii_alphanumeric() || matches!(ch, '-' | '_' | '.') {
                ch.to_ascii_lowercase()
            } else {
                '-'
            }
        })
        .collect();
    let cleaned = slug.trim_matches('-');
    if cleaned.is_empty() {
        "local-model".to_owned()
    } else {
        cleaned.to_owned()
    }
}

pub(super) fn extract_fleet_members(inventory: &Value) -> Vec<Value> {
    let Some(list) = inventory["aliases"]["fleet"].as_array() else {
        return Vec::new();
    };
    let mut indexed: Vec<(i64, usize, Value)> = list
        .iter()
        .enumerate()
        .filter(|(_, item)| {
            item.is_object()
                && item["model"]
                    .as_str()
                    .is_some_and(|m| !m.trim().is_empty())
        })
        .map(|(idx, item)| {
            let rank = item["quality_rank"].as_i64().unwrap_or(idx as i64);
            (rank, idx, item.clone())
        })
        .collect();
    indexed.sort_by_key(|(rank, idx, _)| (*rank, *idx));
    indexed
        .into_iter()
        .enumerate()
        .map(|(rank, (_, _, mut item))| {
            if let Some(obj) = item.as_object_mut() {
                obj.insert("quality_rank".into(), json!(rank as i64));
            }
            item
        })
        .collect()
}

pub(super) fn reorder_fleet_members(members: &mut [Value], idx: usize, delta: isize) -> bool {
    if idx >= members.len() || delta == 0 {
        return false;
    }
    let target = idx as isize + delta;
    if target < 0 || (target as usize) >= members.len() {
        return false;
    }
    members.swap(idx, target as usize);
    for (rank, entry) in members.iter_mut().enumerate() {
        if let Some(obj) = entry.as_object_mut() {
            obj.insert("quality_rank".into(), json!(rank as i64));
        }
    }
    true
}

pub(super) fn fleet_member_summary(member: &Value, rank: usize) -> (String, String, String) {
    let rank_label = format!("rank {rank}");
    let model = member["model"]
        .as_str()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .unwrap_or("—")
        .to_owned();
    let mut meta = Vec::new();
    if let Some(floor) = member["floor"]
        .as_str()
        .map(str::trim)
        .filter(|s| !s.is_empty())
    {
        meta.push(floor.to_owned());
    }
    if let Some(role) = member["role"]
        .as_str()
        .map(str::trim)
        .filter(|s| !s.is_empty())
    {
        meta.push(role.to_owned());
    }
    if member["text_only"] == true {
        meta.push("text-only".to_owned());
    }
    (rank_label, model, meta.join(" · "))
}

pub(super) fn merge_aliases(current: &Value, proposed: Option<&Value>) -> Value {
    let mut merged = current.as_object().cloned().unwrap_or_default();
    if let Some(prop_obj) = proposed.and_then(Value::as_object) {
        for (k, v) in prop_obj {
            merged.insert(k.clone(), v.clone());
        }
    }
    Value::Object(merged)
}

pub(super) fn merge_aliases_with_fleet(
    current: &Value,
    proposed: Option<&Value>,
    fleet_override: Option<&[Value]>,
) -> Value {
    let mut merged = merge_aliases(current, proposed);
    if let Some(fleet) = fleet_override
        && let Some(obj) = merged.as_object_mut()
    {
        obj.insert("fleet".into(), Value::Array(fleet.to_vec()));
    }
    merged
}

pub(super) fn build_save_apply_payload(
    tiers: Value,
    aliases: Value,
    channel_updates: Value,
    client_prefs: Value,
) -> Value {
    json!({
        "tiers": tiers,
        "aliases": aliases,
        "channel_updates": channel_updates,
        "client_prefs": client_prefs,
        "apply": true,
    })
}

pub(super) fn has_non_empty_object(value: &Value) -> bool {
    value.as_object().is_some_and(|obj| !obj.is_empty())
}

pub(super) fn extract_latest_history_results(runs: &[Value]) -> (Value, String, String) {
    if runs.is_empty() {
        return (Value::Null, String::new(), String::new());
    }
    if let Some(first) = runs.first()
        && first["results"].is_array()
    {
        let run_id = first["run_id"].as_str().unwrap_or("").to_owned();
        let profile = first["profile"].as_str().unwrap_or("");
        let meta = [run_id.as_str(), profile]
            .into_iter()
            .filter(|s| !s.is_empty())
            .collect::<Vec<_>>()
            .join(" · ");
        return (first["results"].clone(), run_id, meta);
    }
    let Some(latest) = runs.last() else {
        return (Value::Null, String::new(), String::new());
    };
    let run_id = latest["run_id"].as_str().unwrap_or("").to_owned();
    let profile = latest["profile"].as_str().unwrap_or("");
    let rows: Vec<Value> = if !run_id.is_empty() {
        runs.iter()
            .filter(|row| row["run_id"].as_str() == Some(run_id.as_str()))
            .cloned()
            .collect()
    } else {
        runs.iter().rev().take(12).cloned().collect()
    };
    let meta = [run_id.as_str(), profile]
        .into_iter()
        .filter(|s| !s.is_empty())
        .collect::<Vec<_>>()
        .join(" · ");
    (Value::Array(rows), run_id, meta)
}

pub(super) fn proposed_tier_picks(
    proposed: &Value,
    rankings: &Value,
) -> (Option<String>, Option<String>, Option<String>) {
    let first_alias_model = |key: &str| -> Option<String> {
        proposed[key]
            .as_array()
            .and_then(|arr| arr.first())
            .and_then(|entry| entry["model"].as_str())
            .map(str::trim)
            .filter(|s| !s.is_empty())
            .map(str::to_owned)
    };
    let small = first_alias_model("solar_eco").or_else(|| first_alias_model("fast_chat"));
    let large = first_alias_model("swarm").or_else(|| first_alias_model("knowledge"));
    let vision = rankings["vision"]
        .as_array()
        .and_then(|arr| arr.first())
        .and_then(|entry| entry["route"].as_str())
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_owned);
    (small, large, vision)
}

pub(super) fn extract_action_message(value: &Value) -> String {
    let mut parts = Vec::new();
    for key in ["detail", "warning", "status"] {
        if let Some(text) = value[key].as_str().map(str::trim).filter(|s| !s.is_empty())
            && !parts.iter().any(|existing: &String| existing == text)
        {
            parts.push(text.to_owned());
        }
    }
    if value["rolled_back"] == true {
        parts.push("Rolled back automatically.".into());
    }
    if parts.is_empty() {
        if value["applied"] == true {
            "Saved and applied to Powergate.".into()
        } else if value["swapped"] == true {
            "Local worker swapped and verified.".into()
        } else if value["unloaded"] == true {
            "Local worker unloaded.".into()
        } else if let Some(target) = value["restored"]
            .as_str()
            .map(str::trim)
            .filter(|s| !s.is_empty())
        {
            format!("Restored {target} backup and verified.")
        } else if value["restored"] == true {
            "Backup restored and verified.".into()
        } else if value["ok"] == true {
            "Action completed.".into()
        } else {
            "Action did not complete.".into()
        }
    } else {
        parts.join(" · ")
    }
}

fn truncate_col(text: &str, max_chars: usize) -> String {
    let count = text.chars().count();
    if count <= max_chars {
        return text.to_owned();
    }
    if max_chars <= 1 {
        return "…".to_owned();
    }
    let mut s: String = text.chars().take(max_chars - 1).collect();
    s.push('…');
    s
}

fn format_pct(value: &Value, decimals: usize) -> String {
    let Some(num) = value.as_f64().filter(|v| v.is_finite()) else {
        return "—".to_owned();
    };
    let pct = if (0.0..=1.0).contains(&num) {
        num * 100.0
    } else {
        num
    };
    format!("{pct:.decimals$}%")
}

fn format_ms(ms: f64) -> String {
    if !ms.is_finite() || ms < 0.0 {
        "—".to_owned()
    } else if ms >= 1000.0 {
        format!("{:.2}s", ms / 1000.0)
    } else {
        format!("{ms:.0}ms")
    }
}

fn format_ms_val(value: &Value) -> String {
    value
        .as_f64()
        .filter(|v| v.is_finite() && *v >= 0.0)
        .map(format_ms)
        .unwrap_or_else(|| "—".to_owned())
}

fn format_f64(value: &Value, decimals: usize) -> String {
    value
        .as_f64()
        .filter(|v| v.is_finite())
        .map(|v| format!("{v:.decimals$}"))
        .unwrap_or_else(|| "—".to_owned())
}

#[cfg(test)]
fn format_benchmark_table(
    rankings: &Value,
    results: &Value,
    active_profile: &str,
    run_meta: &str,
) -> String {
    format_benchmark_table_with_specs(
        rankings,
        results,
        active_profile,
        run_meta,
        &BTreeMap::new(),
    )
}

fn lookup_route_spec<'a>(
    route: &str,
    channel: Option<&str>,
    specs: &'a BTreeMap<String, String>,
) -> Option<&'a str> {
    specs
        .get(route)
        .or_else(|| channel.and_then(|ch| specs.get(ch)))
        .or_else(|| route.split(':').next().and_then(|ch| specs.get(ch)))
        .map(String::as_str)
}

pub(super) fn format_benchmark_table_with_specs(
    rankings: &Value,
    results: &Value,
    active_profile: &str,
    run_meta: &str,
    route_specs: &BTreeMap<String, String>,
) -> String {
    let mut sections = Vec::new();
    let mut showed_spec_column = false;

    if let Some(rank_map) = rankings.as_object()
        && !rank_map.is_empty()
    {
        let mut keys: Vec<&String> = rank_map.keys().collect();
        keys.sort();
        if let Some(pos) = keys
            .iter()
            .position(|k| k.as_str() == active_profile)
            .or_else(|| keys.iter().position(|k| k.as_str() == "swarm"))
        {
            let primary = keys.remove(pos);
            keys.insert(0, primary);
        }
        for profile_name in keys {
            let Some(rows) = rank_map[profile_name].as_array() else {
                continue;
            };
            if rows.is_empty() {
                continue;
            }
            let has_specs = rows.iter().any(|row| {
                row["route"]
                    .as_str()
                    .and_then(|r| lookup_route_spec(r, None, route_specs))
                    .is_some()
            });
            if has_specs {
                showed_spec_column = true;
            }
            let mut lines = Vec::new();
            lines.push(format!("Rankings · {profile_name}"));
            if has_specs {
                lines.push(format!(
                    "{:<21} {:<27} {:>4} {:>5} {:>5} {:>5} {:>5} {:>6} {:^3} {:>6}",
                    "Route",
                    "Profile",
                    "Pass",
                    "EB%",
                    "LCB95",
                    "tok/s",
                    "p50",
                    "Wh/req",
                    "Par",
                    "P(win)"
                ));
                lines.push("─".repeat(96));
            } else {
                lines.push(format!(
                    "{:<26} {:>6} {:>6} {:>6} {:>6} {:>7} {:>7}  {:^3}  {:>6}",
                    "Route", "Pass", "EB%", "LCB95", "tok/s", "p50", "Wh/req", "Par", "P(win)"
                ));
                lines.push("─".repeat(83));
            }
            for row in rows {
                let raw_route = row["route"].as_str().unwrap_or("—");
                let pass = format_pct(&row["pass_rate"], 0);
                let eb = format_pct(&row["eb_score"], 1);
                let lcb = format_pct(&row["lcb95"], 1);
                let tps = format_f64(&row["decode_tok_s"], 1);
                let p50 = format_ms_val(&row["lat_p50_ms"]);
                let wh = format_f64(&row["wh_per_req"], 3);
                let pareto = if row["pareto"] == true { "★" } else { "·" };
                let pwin = format_pct(&row["win_prob"], 0);
                if has_specs {
                    let route = truncate_col(raw_route, 21);
                    let spec = truncate_col(
                        lookup_route_spec(raw_route, None, route_specs).unwrap_or("—"),
                        27,
                    );
                    lines.push(format!(
                        "{route:<21} {spec:<27} {pass:>4} {eb:>5} {lcb:>5} {tps:>5} {p50:>5} {wh:>6} {pareto:^3} {pwin:>6}"
                    ));
                } else {
                    let route = truncate_col(raw_route, 26);
                    lines.push(format!(
                        "{route:<26} {pass:>6} {eb:>6} {lcb:>6} {tps:>6} {p50:>7} {wh:>7}  {pareto:^3}  {pwin:>6}"
                    ));
                }
            }
            sections.push(lines.join("\n"));
        }
    }

    if let Some(trials) = results.as_array()
        && !trials.is_empty()
    {
        let has_trial_specs = !showed_spec_column
            && trials.iter().any(|trial| {
                trial["route"]
                    .as_str()
                    .and_then(|r| lookup_route_spec(r, trial["channel"].as_str(), route_specs))
                    .is_some()
            });
        let mut lines = Vec::new();
        let heading = if run_meta.is_empty() {
            "Latest Trial Measurements".to_owned()
        } else {
            format!("Latest Trial Measurements ({run_meta})")
        };
        lines.push(heading);
        if has_trial_specs {
            lines.push(format!(
                "{:<22} {:<28} {:>5} {:>5} {:>6} {:>6} {:>6} {:>5} {:>4} {:>6} {}",
                "Route",
                "Profile",
                "Think",
                "Pass",
                "Cold",
                "TTFT",
                "p50",
                "tok/s",
                "W",
                "Wh/req",
                "Status"
            ));
            lines.push("─".repeat(109));
        } else {
            lines.push(format!(
                "{:<24} {:>5} {:>5} {:>7} {:>7} {:>7} {:>6} {:>4} {:>7} {}",
                "Route", "Think", "Pass", "Cold", "TTFT", "p50", "tok/s", "W", "Wh/req", "Status"
            ));
            lines.push("─".repeat(86));
        }
        for trial in trials {
            let raw_route = trial["route"].as_str().unwrap_or("—");
            let think = match trial["thinking_mode"].as_str() {
                Some(s) if !s.is_empty() => truncate_col(s, 5),
                _ => match trial["thinking_mode"].as_bool() {
                    Some(true) => "on".into(),
                    Some(false) => "off".into(),
                    None => "—".into(),
                },
            };
            let pass = match (trial["passed"].as_u64(), trial["total"].as_u64()) {
                (Some(p), Some(t)) if t > 0 => format!("{p}/{t}"),
                _ => format_pct(&trial["pass_rate"], 0),
            };
            let cold = format_ms_val(&trial["cold_start_ms"]);
            let ttft = format_ms_val(&trial["ttft_ms_p50"]);
            let p50 = format_ms_val(&trial["lat_p50_ms"]);
            let tps = format_f64(&trial["decode_tok_s"], 1);
            let draw = format_f64(&trial["draw_w"], 0);
            let wh = format_f64(&trial["energy_wh_per_req"], 3);
            let status = trial["status"]
                .as_str()
                .filter(|s| !s.is_empty())
                .unwrap_or_else(|| {
                    if trial["error"].as_str().is_some_and(|e| !e.is_empty()) {
                        "error"
                    } else {
                        "ok"
                    }
                });
            if has_trial_specs {
                let route = truncate_col(raw_route, 22);
                let spec = truncate_col(
                    lookup_route_spec(raw_route, trial["channel"].as_str(), route_specs)
                        .unwrap_or("—"),
                    28,
                );
                lines.push(format!(
                    "{route:<22} {spec:<28} {think:>5} {pass:>5} {cold:>6} {ttft:>6} {p50:>6} {tps:>5} {draw:>4} {wh:>6} {status}"
                ));
            } else {
                let route = truncate_col(raw_route, 24);
                lines.push(format!(
                    "{route:<24} {think:>5} {pass:>5} {cold:>7} {ttft:>7} {p50:>7} {tps:>6} {draw:>4} {wh:>7} {status}"
                ));
            }
        }
        sections.push(lines.join("\n"));
    }

    if sections.is_empty() {
        "No benchmark runs recorded yet.\nSelect candidate routes above and click Run Benchmark."
            .to_owned()
    } else {
        sections.join("\n\n")
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_streamed_benchmark_progress_lines() {
        assert_eq!(
            parse_progress_line("[2/6] Running quick on local:model"),
            (Some((2, 6)), "Running quick on local:model")
        );
        assert_eq!(parse_progress_line("[3/3]"), (Some((3, 3)), ""));
        assert_eq!(
            parse_progress_line("Computing Empirical-Bayes rankings"),
            (None, "Computing Empirical-Bayes rankings")
        );
    }

    #[test]
    fn extracts_routes_aliases_and_verified_packs_dynamically() {
        let inv = json!({
            "channels": [
                {
                    "name": "edge-a",
                    "capability": "text",
                    "draw_w": 18.0,
                    "backend_running": true,
                    "routes": ["edge-a:model-small", "edge-a:model-fast"]
                },
                {
                    "name": "local-v",
                    "capability": "vision",
                    "draw_w": 22.0,
                    "backend_running": false,
                    "models": ["vision-pack"]
                }
            ],
            "aliases": {
                "fleet": [{"model": "edge-a:model-small"}],
                "agent": [{"model": "edge-a:model-small"}]
            },
            "local_packs": [
                {"id": "pack-verified", "kind": "mlx", "path": "/tmp/a", "size_gb": 7.2, "verified_weights": true},
                {"id": "pack-stub", "kind": "mlx", "path": "/tmp/b", "size_gb": 0.0, "verified_weights": false},
                {"id": "pack-gguf", "kind": "gguf", "path": "/tmp/c", "size_gb": 5.4, "verified_weights": true}
            ]
        });

        assert_eq!(
            channel_routes(&inv, Some("text")),
            vec!["edge-a:model-small", "edge-a:model-fast"]
        );
        assert_eq!(
            channel_routes(&inv, Some("vision")),
            vec!["local-v:vision-pack"]
        );
        assert_eq!(alias_names(&inv), vec!["agent", "fleet"]);

        let mlx_packs = verified_packs_for_kind(&inv, "mlx");
        assert_eq!(mlx_packs.len(), 1);
        assert_eq!(mlx_packs[0].id, "pack-verified");

        let vision_cands = candidate_routes_for_profile(&inv, "vision");
        assert_eq!(vision_cands.len(), 1);
        assert_eq!(vision_cands[0].route, "local-v:vision-pack");
    }

    #[test]
    fn formats_rankings_and_trial_results_cleanly() {
        let rankings = json!({
            "standard": [
                {
                    "route": "local-mlx:model-a",
                    "pass_rate": 1.0,
                    "eb_score": 0.884,
                    "lcb95": 0.792,
                    "decode_tok_s": 42.5,
                    "lat_p50_ms": 1180.0,
                    "wh_per_req": 0.014,
                    "pareto": true,
                    "win_prob": 0.64
                }
            ]
        });
        let results = json!([
            {
                "route": "local-mlx:model-a",
                "thinking_mode": "off",
                "passed": 6,
                "total": 6,
                "cold_start_ms": 0.0,
                "ttft_ms_p50": 180.0,
                "lat_p50_ms": 1180.0,
                "decode_tok_s": 42.5,
                "draw_w": 18.0,
                "energy_wh_per_req": 0.014,
                "status": "ok"
            }
        ]);
        let table =
            format_benchmark_table(&rankings, &results, "standard", "run b_01 · standard");
        assert!(table.contains("Rankings · standard"));
        assert!(table.contains("local-mlx:model-a"));
        assert!(table.contains("88.4%"));
        assert!(table.contains("79.2%"));
        assert!(table.contains("1.18s"));
        assert!(table.contains("★"));
        assert!(table.contains("64%"));
        assert!(table.contains("6/6"));
        assert!(table.contains("180ms"));
    }

    #[test]
    fn derives_swap_alias_and_merges_aliases() {
        assert_eq!(
            derive_swap_alias("org/New-Pack-Q4.gguf", "old-pack", "old-alias"),
            "new-pack-q4"
        );
        assert_eq!(
            derive_swap_alias("same-pack", "same-pack", "custom-alias"),
            "custom-alias"
        );
        let merged = merge_aliases(
            &json!({"solar_eco": [{"model": "a"}], "fast_chat": [{"model": "b"}]}),
            Some(&json!({"swarm": [{"model": "c"}], "solar_eco": [{"model": "d"}]})),
        );
        assert_eq!(merged["swarm"][0]["model"], "c");
        assert_eq!(merged["solar_eco"][0]["model"], "d");
        assert_eq!(merged["fast_chat"][0]["model"], "b");
    }

    #[test]
    fn proposed_tier_picks_uses_valid_pool_alias_keys_and_vision_ranking() {
        let proposed = json!({
            "solar_eco": [{"model": "edge-a:small-4b", "quality_rank": 1}],
            "fast_chat": [{"model": "edge-a:fast-2b", "quality_rank": 1}],
            "swarm": [{"model": "gpu-box:large-12b", "quality_rank": 1}]
        });
        let (small, large, vision) = proposed_tier_picks(&proposed, &json!({}));
        assert_eq!(small.as_deref(), Some("edge-a:small-4b"));
        assert_eq!(large.as_deref(), Some("gpu-box:large-12b"));
        assert_eq!(vision, None);

        let fallback = json!({
            "fast_chat": [{"model": "edge-a:fast-2b"}],
            "knowledge": [{"model": "gpu-box:large-12b"}]
        });
        let rankings = json!({"vision": [{"route": "local-mlx:vision-12b"}]});
        let (small, large, vision) = proposed_tier_picks(&fallback, &rankings);
        assert_eq!(small.as_deref(), Some("edge-a:fast-2b"));
        assert_eq!(large.as_deref(), Some("gpu-box:large-12b"));
        assert_eq!(vision.as_deref(), Some("local-mlx:vision-12b"));
    }

    #[test]
    fn action_message_handles_string_and_boolean_restored_and_table_floats_swarm() {
        assert_eq!(
            extract_action_message(&json!({"ok": true, "restored": "gate"})),
            "Restored gate backup and verified."
        );
        assert_eq!(
            extract_action_message(&json!({"ok": true, "restored": true})),
            "Backup restored and verified."
        );
        let rankings = json!({
            "code": [{"route": "a:m1", "pass_rate": 0.9}],
            "swarm": [{"route": "b:m2", "pass_rate": 1.0}]
        });
        let rendered = format_benchmark_table(&rankings, &Value::Null, "quick", "");
        let swarm_pos = rendered.find("Rankings · swarm").unwrap();
        let code_pos = rendered.find("Rankings · code").unwrap();
        assert!(swarm_pos < code_pos);
    }

    #[test]
    fn channel_summary_distinguishes_local_remote_and_circuit_states() {
        let (head, metrics, badge) = channel_status_summary(&json!({
            "name": "worker-x",
            "capability": "text",
            "energy_class": "medium",
            "routes": ["worker-x:model-1"],
            "draw_w": 24.0,
            "context_window": 32768,
            "inflight": 1,
            "max_inflight": 2,
            "latency_ms": 420.0,
            "backend_running": true,
            "remote_deploy_hint": "scripts/deploy.py --host worker-x"
        }));
        assert!(head.contains("● worker-x · text · medium · Warm"));
        assert!(metrics.contains("worker-x:model-1 · 24 W · ctx 32k · 1/2 slots · 420ms"));
        assert_eq!(badge, "Remote — deploy via CLI");

        let (_, _, local_badge) = channel_status_summary(&json!({
            "name": "local-w",
            "capability": "vision",
            "on_demand": true,
            "local_worker_service": "vision"
        }));
        assert_eq!(local_badge, "Local Mac worker");
    }

    #[test]
    fn channel_card_surfaces_declarative_metadata_and_benchmark_profiles() {
        let ch = json!({
            "name": "gpu-box",
            "capability": "text",
            "energy_class": "high",
            "routes": ["gpu-box:medium-9b"],
            "family": "family-a",
            "accelerator": "gpu",
            "size_class": "medium",
            "context_window": 16384,
            "draw_w": 75.0,
            "inflight": 0,
            "max_inflight": 2,
            "backend_running": true
        });
        let (head, meta, metrics, _origin) = channel_card_summary(&ch);
        assert!(head.contains("● gpu-box · text · high · Warm"));
        assert_eq!(meta.as_deref(), Some("family-a · gpu · medium · 16K"));
        assert!(metrics.contains("gpu-box:medium-9b · 75 W · 0/2 slots"));
        assert!(!metrics.contains("ctx 16k"));

        let inv = json!({"channels": [ch]});
        let specs = channel_specs_by_route(Some(&inv));
        let rankings = json!({
            "swarm": [{
                "route": "gpu-box:medium-9b",
                "pass_rate": 1.0,
                "eb_score": 0.91,
                "lcb95": 0.82,
                "decode_tok_s": 54.0,
                "lat_p50_ms": 1100.0,
                "wh_per_req": 0.02,
                "pareto": true,
                "win_prob": 0.65
            }]
        });
        let table =
            format_benchmark_table_with_specs(&rankings, &Value::Null, "swarm", "", &specs);
        assert!(table.contains("Profile"));
        assert!(table.contains("family-a · gpu · medium · …"));
    }

    #[test]
    fn extracts_latest_history_from_both_flat_jsonl_and_nested_runs() {
        let flat = vec![
            json!({"run_id": "b_old", "profile": "quick", "route": "a:m1", "passed": 2, "total": 2}),
            json!({"run_id": "b_new", "profile": "standard", "route": "a:m1", "passed": 5, "total": 6}),
            json!({"run_id": "b_new", "profile": "standard", "route": "b:m2", "passed": 6, "total": 6}),
        ];
        let (rows, run_id, meta) = extract_latest_history_results(&flat);
        assert_eq!(run_id, "b_new");
        assert_eq!(meta, "b_new · standard");
        assert_eq!(rows.as_array().unwrap().len(), 2);

        let nested = vec![json!({
            "run_id": "b_nested",
            "profile": "vision",
            "results": [{"route": "v:m", "passed": 1, "total": 1}]
        })];
        let (rows, run_id, meta) = extract_latest_history_results(&nested);
        assert_eq!(run_id, "b_nested");
        assert_eq!(meta, "b_nested · vision");
        assert_eq!(rows.as_array().unwrap().len(), 1);
    }

    #[test]
    fn extracts_reorders_and_merges_fleet_priority_ranks() {
        let inv = json!({
            "aliases": {
                "agent": [{"model": "gpu-box:large-12b", "quality_rank": 0}],
                "fleet": [
                    {"model": "edge-a:small-4b", "floor": "small", "role": "balanced", "quality_rank": 2},
                    {"model": "gpu-box:large-12b", "floor": "large", "role": "primary", "quality_rank": 0},
                    {"model": "local-gguf:compact-9b", "floor": "small", "role": "local", "quality_rank": 1, "text_only": true}
                ]
            }
        });
        let mut members = extract_fleet_members(&inv);
        assert_eq!(members.len(), 3);
        assert_eq!(members[0]["model"], "gpu-box:large-12b");
        assert_eq!(members[0]["quality_rank"], 0);
        assert_eq!(members[1]["model"], "local-gguf:compact-9b");
        assert_eq!(members[1]["quality_rank"], 1);
        assert_eq!(members[2]["model"], "edge-a:small-4b");
        assert_eq!(members[2]["quality_rank"], 2);

        // Boundary moves are no-ops.
        assert!(!reorder_fleet_members(&mut members, 0, -1));
        assert!(!reorder_fleet_members(&mut members, 2, 1));

        // Promote rank 2 -> rank 1 -> rank 0 and confirm normalized ranks.
        assert!(reorder_fleet_members(&mut members, 2, -1));
        assert!(reorder_fleet_members(&mut members, 1, -1));
        assert_eq!(members[0]["model"], "edge-a:small-4b");
        assert_eq!(members[0]["quality_rank"], 0);
        assert_eq!(members[1]["model"], "gpu-box:large-12b");
        assert_eq!(members[1]["quality_rank"], 1);
        assert_eq!(members[2]["model"], "local-gguf:compact-9b");
        assert_eq!(members[2]["quality_rank"], 2);

        let (rank_lbl, model_lbl, meta_lbl) = fleet_member_summary(&members[2], 2);
        assert_eq!(rank_lbl, "rank 2");
        assert_eq!(model_lbl, "local-gguf:compact-9b");
        assert_eq!(meta_lbl, "small · local · text-only");

        let merged = merge_aliases_with_fleet(&inv["aliases"], None, Some(&members));
        assert_eq!(merged["agent"][0]["model"], "gpu-box:large-12b");
        assert_eq!(merged["fleet"][0]["model"], "edge-a:small-4b");
        assert_eq!(merged["fleet"][0]["quality_rank"], 0);
    }
}
