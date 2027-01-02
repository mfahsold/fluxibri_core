//! Pure, AppKit-free live request telemetry formatters (`VoicePipelineState`, `TurnBudgetState`,
//! tool stage titles, and compact Powergate cluster counts).

use serde_json::Value;

/// Unified human-readable stage title for tool invocations across Ask and Voice.
pub fn tool_stage_label(tool: &str) -> String {
    match tool.trim() {
        "web_search" => "Searching the web".into(),
        "web_fetch" | "browser_open" => "Reading web source".into(),
        "document_read" => "Reading local document".into(),
        "memory_write" | "memory_save" => "Saving to memory".into(),
        "memory_search" | "work_recall" => "Checking saved memory".into(),
        name if name.starts_with("memory_") => "Checking saved memory".into(),
        "power_status" => "Checking solar power".into(),
        "system_status" => "Checking devices & energy".into(),
        "note_write" => "Saving household note".into(),
        "note_read" | "note_list" => "Reading household notes".into(),
        "current_time" => "Checking current time".into(),
        name if name.starts_with("workspace_") => "Updating workspace".into(),
        name if !name.is_empty() => format!("Running {name}"),
        _ => "Using a tool".into(),
    }
}

/// Compact cluster/fleet summary string formatted from Powergate channel counts.
pub fn format_cluster_compact(
    online: u64,
    busy: u64,
    standby: u64,
    offline: u64,
    inflight: u64,
) -> String {
    format_cluster_counts(online, busy, standby, offline, inflight, true)
}

/// Shorter cluster/fleet tag for tight horizontal badges.
pub fn format_cluster_short(
    online: u64,
    busy: u64,
    standby: u64,
    offline: u64,
    inflight: u64,
) -> String {
    format_cluster_counts(online, busy, standby, offline, inflight, false)
}

fn format_cluster_counts(
    online: u64,
    busy: u64,
    standby: u64,
    offline: u64,
    inflight: u64,
    include_standby_with_online: bool,
) -> String {
    let active = inflight.max(busy);
    if active > 0 && online > 0 {
        format!("{active} active · {online} online")
    } else if active > 0 {
        format!("{active} active")
    } else if include_standby_with_online && online > 0 && standby > 0 {
        format!("{online} online, {standby} standby")
    } else if online > 0 {
        format!("{online} online")
    } else if standby > 0 {
        format!("{standby} standby")
    } else if offline > 0 {
        format!("{offline} offline")
    } else {
        String::new()
    }
}

/// Pure Voice pipeline renderer for `ActivityCard` (tested independently of AppKit).
#[derive(Default)]
pub(super) struct VoicePipelineState {
    pub(super) asr_mode: String,
    pub(super) asr_backend: String,
    pub(super) asr_model: String,
    pub(super) asr_fallback: bool,
    pub(super) asr_duration_ms: Option<u64>,
    pub(super) route_phase: String,
    pub(super) route_pool: String,
    pub(super) tts_tier: String,
    pub(super) tts_model: String,
    pub(super) tts_fallback: bool,
    pub(super) cluster_badge: String,
    pub(super) cluster_short: String,
    pub(super) grant_seconds: Option<u64>,
    pub(super) grant_tts_tier: String,
}

impl VoicePipelineState {
    pub(super) fn clear(&mut self) {
        self.asr_mode.clear();
        self.asr_backend.clear();
        self.asr_model.clear();
        self.asr_fallback = false;
        self.asr_duration_ms = None;
        self.route_phase.clear();
        self.route_pool.clear();
        self.tts_tier.clear();
        self.tts_model.clear();
        self.tts_fallback = false;
        self.cluster_badge.clear();
        self.cluster_short.clear();
        self.grant_seconds = None;
        self.grant_tts_tier.clear();
    }

    fn ear_label(&self, verbose: bool) -> String {
        let info = if !self.asr_model.is_empty() {
            if self.asr_fallback {
                format!("{} fallback", self.asr_model)
            } else if verbose && !self.asr_mode.is_empty() && self.asr_mode != self.asr_model {
                format!("{} · {}", self.asr_mode, self.asr_model)
            } else {
                self.asr_model.clone()
            }
        } else if !self.asr_backend.is_empty() {
            if self.asr_fallback {
                format!("{} fallback", self.asr_backend)
            } else {
                self.asr_backend.clone()
            }
        } else if !self.asr_mode.is_empty() {
            if self.asr_fallback {
                format!("{} fallback", self.asr_mode)
            } else {
                self.asr_mode.clone()
            }
        } else {
            String::new()
        };
        if info.is_empty() {
            "Ear".into()
        } else {
            format!("Ear ({info})")
        }
    }

    fn brain_label(
        &self,
        channel: &str,
        model: &str,
        warm: Option<bool>,
        stage_code: &str,
        include_model: bool,
    ) -> String {
        let loc = match (
            !channel.is_empty() && channel != "default",
            include_model && !model.is_empty(),
        ) {
            (true, true) => format!("{channel} · {model}"),
            (false, true) => model.to_owned(),
            (true, false) => channel.to_owned(),
            (false, false) => String::new(),
        };
        let state = if self.route_phase == "waking" || stage_code == "waking" {
            "waking"
        } else if warm == Some(false) {
            "cold"
        } else if warm == Some(true) {
            "warm"
        } else {
            ""
        };
        match (!loc.is_empty(), !state.is_empty()) {
            (true, true) => format!("Brain ({loc}, {state})"),
            (true, false) => format!("Brain ({loc})"),
            (false, true) => format!("Brain ({state})"),
            (false, false) => "Brain".into(),
        }
    }

    fn mouth_label(&self, verbose: bool) -> String {
        let base = if verbose && !self.tts_model.is_empty() && !self.tts_tier.is_empty() {
            format!("{} · {}", self.tts_tier, self.tts_model)
        } else if !self.tts_model.is_empty() {
            self.tts_model.clone()
        } else if !self.tts_tier.is_empty() {
            self.tts_tier.clone()
        } else if !self.grant_tts_tier.is_empty() {
            self.grant_tts_tier.clone()
        } else {
            String::new()
        };
        let info = if self.tts_fallback && !base.is_empty() {
            format!("{base}, fallback")
        } else if self.tts_fallback {
            "fallback".into()
        } else {
            base
        };
        if info.is_empty() {
            "Mouth".into()
        } else {
            format!("Mouth ({info})")
        }
    }

    #[cfg(test)]
    fn render_pipeline(
        &self,
        stage_code: &str,
        channel: &str,
        model: &str,
        warm: Option<bool>,
        finding: &str,
    ) -> String {
        self.render_pipeline_variant(
            stage_code,
            channel,
            model,
            warm,
            finding,
            PipelineDetail::Full,
        )
    }

    fn render_pipeline_variant(
        &self,
        stage_code: &str,
        channel: &str,
        model: &str,
        warm: Option<bool>,
        finding: &str,
        detail: PipelineDetail,
    ) -> String {
        let ear_mark = if matches!(stage_code, "transcribing" | "asr_fallback") {
            "●"
        } else {
            "✓"
        };
        let brain_mark = match stage_code {
            "transcribing" | "asr_fallback" => "○",
            "tool" | "speaking" | "tts_fallback" => "✓",
            _ => "●",
        };
        let mouth_mark = if matches!(stage_code, "speaking" | "tts_fallback") {
            "●"
        } else {
            "○"
        };
        let (ear_text, brain_text, mouth_text) = match detail {
            PipelineDetail::Full => (
                self.ear_label(true),
                self.brain_label(channel, model, warm, stage_code, true),
                self.mouth_label(true),
            ),
            PipelineDetail::ConciseIo => (
                self.ear_label(false),
                self.brain_label(channel, model, warm, stage_code, true),
                self.mouth_label(false),
            ),
            PipelineDetail::ConciseBrain => (
                self.ear_label(false),
                self.brain_label(channel, model, warm, stage_code, false),
                self.mouth_label(false),
            ),
            PipelineDetail::Minimal => (
                "Ear".into(),
                self.brain_label("", "", warm, stage_code, false),
                "Mouth".into(),
            ),
        };
        let ear = format!("{ear_mark} {ear_text}");
        let brain = format!("{brain_mark} {brain_text}");
        let mouth = format!("{mouth_mark} {mouth_text}");
        if stage_code == "tool" {
            format!("{ear} › {brain} › ● Tool › {mouth}")
        } else if !finding.is_empty() {
            format!("{ear} › {brain} › ✓ Tool › {mouth}")
        } else {
            format!("{ear} › {brain} › {mouth}")
        }
    }

    pub(super) fn pipeline_candidates(
        &self,
        stage_code: &str,
        channel: &str,
        model: &str,
        warm: Option<bool>,
        finding: &str,
    ) -> Vec<String> {
        let mut out = Vec::with_capacity(4);
        for detail in [
            PipelineDetail::Full,
            PipelineDetail::ConciseIo,
            PipelineDetail::ConciseBrain,
            PipelineDetail::Minimal,
        ] {
            let candidate =
                self.render_pipeline_variant(stage_code, channel, model, warm, finding, detail);
            if !out.contains(&candidate) {
                out.push(candidate);
            }
        }
        out
    }
}

#[derive(Clone, Copy)]
enum PipelineDetail {
    Full,
    ConciseIo,
    ConciseBrain,
    Minimal,
}

/// Pure observational `kind="budget"` turn telemetry (from `harness/turn_budget.py`
/// via `harness/ask.py`), formatted into width-adaptive single-line candidates.
#[derive(Clone, Debug, Default, PartialEq)]
pub(crate) struct TurnBudgetState {
    pub used_tokens: u64,
    pub context_window: u64,
    pub usage_pct: Option<f64>,
    pub round: u64,
    pub max_rounds: u64,
    pub pruned: u64,
    pub saved_tokens: u64,
    pub power_tier: String,
    pub power_tokens: u64,
    pub power_surplus_w: Option<f64>,
    pub meter: String,
}

impl TurnBudgetState {
    pub(crate) fn from_event(event: &Value) -> Option<Self> {
        let used_tokens = event["used_tokens"]
            .as_u64()
            .or_else(|| event["estimated_tokens"].as_u64())
            .unwrap_or(0);
        let context_window = event["context_window"].as_u64().unwrap_or(0);
        let usage_pct = event["context_pct"]
            .as_f64()
            .or_else(|| event["usage_pct"].as_f64())
            .filter(|v| v.is_finite() && *v >= 0.0)
            .or_else(|| {
                (context_window > 0)
                    .then(|| (used_tokens as f64 * 100.0) / context_window as f64)
            });
        let round = event["tool_round"]
            .as_u64()
            .or_else(|| event["round"].as_u64())
            .unwrap_or(0);
        let max_rounds = event["max_tool_rounds"]
            .as_u64()
            .or_else(|| event["max_rounds"].as_u64())
            .unwrap_or(0);
        let pruned = event["pruned_count"]
            .as_u64()
            .or_else(|| event["pruned_tool_outputs"].as_u64())
            .unwrap_or(0);
        let saved_tokens = event["saved_tokens"].as_u64().unwrap_or(0);
        let power_tier = event["power_tier"]
            .as_str()
            .map(str::trim)
            .filter(|s| !s.is_empty() && s.len() <= 24 && !s.chars().any(char::is_control))
            .unwrap_or_default()
            .to_owned();
        let power_tokens = event["power_tokens"]
            .as_u64()
            .or_else(|| event["power_max_tokens"].as_u64())
            .unwrap_or(0);
        let power_surplus_w = event["power_surplus_w"]
            .as_f64()
            .or_else(|| {
                event["power_surplus_w"]
                    .as_str()
                    .and_then(|v| v.parse::<f64>().ok())
            })
            .filter(|v| v.is_finite());
        let meter = event["meter"]
            .as_str()
            .map(str::trim)
            .filter(|s| !s.is_empty() && s.len() <= 240 && !s.chars().any(char::is_control))
            .unwrap_or_default()
            .to_owned();

        if used_tokens == 0
            && context_window == 0
            && round == 0
            && max_rounds == 0
            && pruned == 0
            && power_tier.is_empty()
            && power_tokens == 0
        {
            return None;
        }
        Some(Self {
            used_tokens,
            context_window,
            usage_pct,
            round,
            max_rounds,
            pruned,
            saved_tokens,
            power_tier,
            power_tokens,
            power_surplus_w,
            meter,
        })
    }

    fn format_used(tokens: u64) -> String {
        if tokens >= 1000 {
            let tenths = (tokens as f64 / 100.0).round() as u64;
            if tenths.is_multiple_of(10) {
                format!("{}k", tenths / 10)
            } else {
                format!("{:.1}k", tenths as f64 / 10.0)
            }
        } else {
            format!("{tokens}")
        }
    }

    fn format_window(tokens: u64) -> String {
        if tokens >= 1024 && tokens.is_multiple_of(1024) {
            format!("{}k", tokens / 1024)
        } else if tokens >= 1000 && tokens.is_multiple_of(1000) {
            format!("{}k", tokens / 1000)
        } else if tokens >= 1000 {
            format!("{:.1}k", tokens as f64 / 1000.0)
        } else {
            format!("{tokens}")
        }
    }

    fn ctx_segment(&self) -> Option<String> {
        if self.context_window > 0 {
            let used = Self::format_used(self.used_tokens);
            let win = Self::format_window(self.context_window);
            let pct = self
                .usage_pct
                .unwrap_or((self.used_tokens as f64 * 100.0) / self.context_window as f64)
                .round()
                .clamp(0.0, 999.0) as u64;
            Some(format!("ctx ~{used}/{win} ({pct}%)"))
        } else if self.used_tokens > 0 {
            Some(format!("ctx ~{}", Self::format_used(self.used_tokens)))
        } else {
            None
        }
    }

    fn round_segment(&self, short: bool) -> Option<String> {
        if self.max_rounds > 0 {
            Some(if short {
                format!("r{}/{}", self.round, self.max_rounds)
            } else {
                format!("round {}/{}", self.round, self.max_rounds)
            })
        } else if self.round > 0 {
            Some(if short {
                format!("r{}", self.round)
            } else {
                format!("round {}", self.round)
            })
        } else {
            None
        }
    }

    fn pruned_segment(&self, include_saved: bool) -> Option<String> {
        if self.pruned == 0 {
            return None;
        }
        if include_saved && self.saved_tokens > 0 {
            Some(format!(
                "pruned {} (-{})",
                self.pruned,
                Self::format_used(self.saved_tokens)
            ))
        } else {
            Some(format!("pruned {}", self.pruned))
        }
    }

    fn gate_segment(&self, include_tokens: bool) -> Option<String> {
        let mut bits = Vec::new();
        if !self.power_tier.is_empty() {
            bits.push(self.power_tier.clone());
        }
        if include_tokens && self.power_tokens > 0 {
            bits.push(format!("{} tok", self.power_tokens));
        }
        if bits.is_empty() {
            None
        } else {
            Some(format!("gate {}", bits.join(" · ")))
        }
    }

    pub(crate) fn candidates(&self) -> Vec<String> {
        let mut out = Vec::with_capacity(5);
        let mut push = |parts: Vec<Option<String>>| {
            let line = parts.into_iter().flatten().collect::<Vec<_>>().join(" · ");
            if !line.is_empty() && !out.contains(&line) {
                out.push(line);
            }
        };
        push(vec![
            self.ctx_segment(),
            self.round_segment(false),
            self.pruned_segment(true),
            self.gate_segment(true),
        ]);
        push(vec![
            self.ctx_segment(),
            self.round_segment(false),
            self.pruned_segment(false),
            self.gate_segment(false),
        ]);
        push(vec![
            self.ctx_segment(),
            self.round_segment(false),
            self.pruned_segment(false),
        ]);
        push(vec![
            self.ctx_segment(),
            self.round_segment(true),
            self.pruned_segment(false),
        ]);
        push(vec![self.ctx_segment()]);
        drop(push);
        if out.is_empty() {
            let fallback = [
                self.round_segment(false),
                self.pruned_segment(false),
                self.gate_segment(false),
            ]
            .into_iter()
            .flatten()
            .collect::<Vec<_>>()
            .join(" · ");
            if !fallback.is_empty() {
                out.push(fallback);
            }
        }
        out
    }

    pub(crate) fn tooltip(&self) -> String {
        if !self.meter.is_empty() {
            return self.meter.clone();
        }
        self.candidates().into_iter().next().unwrap_or_default()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn voice_pipeline_renders_stages_fallbacks_and_cluster_compact_labels() {
        assert_eq!(format_cluster_compact(4, 0, 2, 0, 0), "4 online, 2 standby");
        assert_eq!(format_cluster_compact(4, 1, 2, 0, 1), "1 active · 4 online");
        assert_eq!(format_cluster_compact(0, 0, 3, 0, 0), "3 standby");
        assert_eq!(format_cluster_compact(0, 0, 0, 2, 0), "2 offline");
        assert_eq!(format_cluster_compact(0, 0, 0, 0, 0), "");

        assert_eq!(tool_stage_label("web_search"), "Searching the web");
        assert_eq!(tool_stage_label("system_status"), "Checking devices & energy");
        assert_eq!(tool_stage_label("power_status"), "Checking solar power");
        assert_eq!(tool_stage_label("memory_search"), "Checking saved memory");
        assert_eq!(tool_stage_label("workspace_export"), "Updating workspace");
        assert_eq!(tool_stage_label("custom_tool"), "Running custom_tool");
        assert_eq!(tool_stage_label(""), "Using a tool");

        let mut vp = VoicePipelineState::default();
        assert_eq!(
            vp.render_pipeline("transcribing", "", "", None, ""),
            "● Ear › ○ Brain › ○ Mouth"
        );
        vp.asr_mode = "remote".into();
        vp.asr_fallback = true;
        assert_eq!(
            vp.render_pipeline("asr_fallback", "", "", None, ""),
            "● Ear (remote fallback) › ○ Brain › ○ Mouth"
        );
        vp.asr_fallback = false;
        vp.asr_mode = "local".into();
        vp.asr_model = "asr-pack".into();
        vp.route_phase = "waking".into();
        assert_eq!(
            vp.render_pipeline("waking", "gpu-box", "large-12b", Some(false), ""),
            "✓ Ear (local · asr-pack) › ● Brain (gpu-box · large-12b, waking) › ○ Mouth"
        );
        vp.route_phase = "generating".into();
        assert_eq!(
            vp.render_pipeline("tool", "gpu-box", "large-12b", Some(true), ""),
            "✓ Ear (local · asr-pack) › ✓ Brain (gpu-box · large-12b, warm) › ● Tool › ○ Mouth"
        );
        vp.tts_tier = "quality".into();
        vp.tts_model = "voice-hd".into();
        vp.tts_fallback = true;
        assert_eq!(
            vp.render_pipeline("tts_fallback", "gpu-box", "large-12b", Some(true), ""),
            "✓ Ear (local · asr-pack) › ✓ Brain (gpu-box · large-12b, warm) › ● Mouth (quality · voice-hd, fallback)"
        );
        assert_eq!(
            vp.render_pipeline("speaking", "gpu-box", "large-12b", Some(true), "4 workers online"),
            "✓ Ear (local · asr-pack) › ✓ Brain (gpu-box · large-12b, warm) › ✓ Tool › ● Mouth (quality · voice-hd, fallback)"
        );
    }

    #[test]
    fn turn_budget_parses_live_and_alias_payloads_and_builds_responsive_candidates() {
        let live = TurnBudgetState::from_event(&serde_json::json!({
            "kind": "budget",
            "used_tokens": 3240,
            "context_window": 16384,
            "context_pct": 19.8,
            "tool_round": 2,
            "max_tool_rounds": 6,
            "pruned_count": 1,
            "saved_tokens": 820,
            "power_tier": "large",
            "power_tokens": 1024,
            "power_surplus_w": 1540.0,
            "meter": "[turn-budget] ctx=3240/16384 (20%) | round=2/6 | gate=large/1024tok/+1540W | pruned=1 (-820tok)"
        }))
        .unwrap();
        let candidates = live.candidates();
        assert_eq!(
            candidates[0],
            "ctx ~3.2k/16k (20%) · round 2/6 · pruned 1 (-820) · gate large · 1024 tok"
        );
        assert!(candidates.contains(&"ctx ~3.2k/16k (20%) · round 2/6 · pruned 1".to_owned()));
        assert!(candidates.contains(&"ctx ~3.2k/16k (20%) · r2/6 · pruned 1".to_owned()));
        assert_eq!(
            candidates.last().map(String::as_str),
            Some("ctx ~3.2k/16k (20%)")
        );
        assert!(live.tooltip().starts_with("[turn-budget] ctx=3240/16384"));

        let alias = TurnBudgetState::from_event(&serde_json::json!({
            "kind": "budget",
            "estimated_tokens": 2048,
            "context_window": 8192,
            "usage_pct": 25.0,
            "round": 1,
            "max_rounds": 3,
            "pruned_tool_outputs": 0,
            "power_tier": "small",
            "power_max_tokens": 512
        }))
        .unwrap();
        let alias_cands = alias.candidates();
        assert!(alias_cands.contains(&"ctx ~2k/8k (25%) · round 1/3".to_owned()));
        assert!(!alias_cands[0].contains("pruned"));

        assert!(TurnBudgetState::from_event(&serde_json::json!({"kind": "budget"})).is_none());
    }
}
