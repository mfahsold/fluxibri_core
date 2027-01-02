//! Live request progress card (`ActivityCard`) displaying active Ask and Voice pipeline stages,
//! worker provenance, findings, and observational `turn_budget` telemetry.

use objc2::MainThreadMarker;
use objc2::rc::Retained;
use objc2_app_kit::*;
use serde_json::Value;
use std::cell::Cell;

use super::chrome::Canvas;
use super::surface::{MeterTone, NeonStyle, NeonSurface};
use super::telemetry::{
    TurnBudgetState, VoicePipelineState, format_cluster_compact, format_cluster_short,
    tool_stage_label,
};
use super::theme_paint::{fade_and_slide, pulse, reduce_motion};
use super::typography::{label, pick_fitting_candidate, tabular_digits};
use super::{ACTIVITY_CARD_HEIGHT, CONTENT, description, rect, string};

/// Live request telemetry card: shows where a request is running (channel + model),
/// current pipeline stage, elapsed time, intermediate tool/section findings, and
/// live observational `turn_budget` context/gate telemetry when present.
pub struct ActivityCard {
    pub(crate) surface: Retained<NeonSurface>,
    canvas: Retained<Canvas>,
    spinner: Retained<NSProgressIndicator>,
    pub headline: Retained<NSTextField>,
    pub badge: Retained<NSTextField>,
    pub detail: Retained<NSTextField>,
    pub budget: Retained<NSTextField>,
    active: bool,
    voice_mode: bool,
    pub has_structured: bool,
    pending_reveal: Cell<bool>,
    animating: Cell<bool>,
    started: Option<std::time::Instant>,
    stage_code: String,
    stage_label: String,
    model: String,
    channel: String,
    tier: String,
    warm: Option<bool>,
    surplus_w: Option<f64>,
    rejected: Vec<String>,
    finding: String,
    fallback_line: String,
    sections_done: Option<(u64, u64)>,
    budget_state: Option<TurnBudgetState>,
    voice: VoicePipelineState,
}

impl ActivityCard {
    pub fn new(mtm: MainThreadMarker) -> Self {
        let surface = NeonSurface::new(NeonStyle::Rainbow, 14.0, mtm);
        surface.enable_hover();
        surface.setHidden(true);
        description(&surface, "Active request progress");

        let canvas = Canvas::new(rect(0.0, 0.0, CONTENT, ACTIVITY_CARD_HEIGHT), mtm);
        surface.addSubview(&canvas);

        let spinner = NSProgressIndicator::new(mtm);
        spinner.setStyle(NSProgressIndicatorStyle::Spinning);
        spinner.setControlSize(NSControlSize::Small);
        spinner.setIndeterminate(true);
        spinner.setDisplayedWhenStopped(true);
        canvas.addSubview(&spinner);

        let headline = label("Working…", 12.0, true, mtm);
        headline.setTextColor(Some(&NSColor::labelColor()));
        canvas.addSubview(&headline);

        let badge = label("", 11.0, false, mtm);
        badge.setAlignment(NSTextAlignment::Right);
        badge.setTextColor(Some(&NSColor::secondaryLabelColor()));
        tabular_digits(&badge, 11.0);
        canvas.addSubview(&badge);

        let detail = label("", 11.0, false, mtm);
        detail.setTextColor(Some(&NSColor::secondaryLabelColor()));
        detail.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        canvas.addSubview(&detail);

        let budget = label("", 10.5, false, mtm);
        budget.setTextColor(Some(&NSColor::secondaryLabelColor()));
        budget.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        tabular_digits(&budget, 10.5);
        budget.setHidden(true);
        description(&budget, "Turn context and gate budget");
        canvas.addSubview(&budget);

        Self {
            surface,
            canvas,
            spinner,
            headline,
            badge,
            detail,
            budget,
            active: false,
            voice_mode: false,
            has_structured: false,
            pending_reveal: Cell::new(false),
            animating: Cell::new(false),
            started: None,
            stage_code: "admitting".into(),
            stage_label: "Working…".into(),
            model: String::new(),
            channel: String::new(),
            tier: String::new(),
            warm: None,
            surplus_w: None,
            rejected: Vec::new(),
            finding: String::new(),
            fallback_line: String::new(),
            sections_done: None,
            budget_state: None,
            voice: VoicePipelineState::default(),
        }
    }

    pub fn is_active(&self) -> bool {
        self.active
    }

    pub fn desired_height(&self, base_height: f64) -> f64 {
        if self.budget_state.is_some() {
            base_height + 18.0
        } else {
            base_height
        }
    }

    pub fn start(&mut self, opening: &str, now: std::time::Instant) {
        self.active = true;
        self.voice_mode = false;
        self.has_structured = false;
        self.started = Some(now);
        self.stage_code = "admitting".into();
        self.stage_label = opening.trim().trim_end_matches('…').to_owned();
        if self.stage_label.is_empty() {
            self.stage_label = "Routing request".into();
        }
        self.model.clear();
        self.channel.clear();
        self.tier.clear();
        self.warm = None;
        self.surplus_w = None;
        self.rejected.clear();
        self.finding.clear();
        self.fallback_line.clear();
        self.sections_done = None;
        self.budget_state = None;
        self.budget.setStringValue(&string(""));
        self.budget.setHidden(true);
        self.voice.clear();
        self.surface.set_micro_gauge(None);
        self.surface.set_phase(0.0);
        self.surface.set_glow(0.8);
        self.surface.setHidden(false);
        self.pending_reveal.set(true);
        self.set_animating(self.is_exposed());
        self.refresh_labels(now);
    }

    pub fn start_voice(&mut self, opening: &str, now: std::time::Instant) {
        self.start(opening, now);
        self.voice_mode = true;
        self.has_structured = true;
        self.stage_code = "transcribing".into();
        let trimmed = opening.trim().trim_end_matches('…');
        self.stage_label = if trimmed.is_empty() {
            "Transcribing".into()
        } else {
            trimmed.to_owned()
        };
        self.refresh_labels(now);
    }

    pub fn set_cluster_badges(&mut self, compact: String, short: String, now: std::time::Instant) {
        self.voice.cluster_badge = compact;
        self.voice.cluster_short = short;
        if self.active {
            self.refresh_labels(now);
        }
    }

    pub fn stop(&mut self) {
        self.active = false;
        self.voice_mode = false;
        self.has_structured = false;
        self.started = None;
        self.budget_state = None;
        self.budget.setStringValue(&string(""));
        self.budget.setHidden(true);
        self.surface.set_micro_gauge(None);
        self.pending_reveal.set(false);
        self.set_animating(false);
        self.surface.setHidden(true);
    }

    fn is_exposed(&self) -> bool {
        self.surface.window().is_some_and(|window| {
            window.isVisible()
                && !window.isMiniaturized()
                && window
                    .occlusionState()
                    .contains(NSWindowOcclusionState::Visible)
        })
    }

    pub fn set_animating(&self, run: bool) {
        let should_run = run && self.active;
        if should_run && !self.animating.get() {
            unsafe { self.spinner.startAnimation(None) };
            self.animating.set(true);
        } else if !should_run && self.animating.get() {
            unsafe { self.spinner.stopAnimation(None) };
            self.animating.set(false);
        }
    }

    pub fn tick(&mut self, now: std::time::Instant) {
        if !self.active || !self.is_exposed() {
            self.set_animating(false);
            return;
        }
        self.set_animating(true);
        if let Some(started) = self.started
            && !reduce_motion()
        {
            let elapsed = now.saturating_duration_since(started);
            self.surface.set_phase(elapsed.as_secs_f64() / 5.0);
            self.surface.set_glow(pulse(elapsed));
        }
        self.refresh_labels(now);
    }

    pub fn set_plain_line(&mut self, line: &str, now: std::time::Instant) {
        if !self.active || self.has_structured {
            return;
        }
        let cleaned = line.lines().next_back().unwrap_or(line).trim();
        if !cleaned.is_empty() {
            self.fallback_line = cleaned.to_owned();
            self.refresh_labels(now);
        }
    }

    pub fn apply_event(&mut self, event: &Value, now: std::time::Instant) {
        if !self.active {
            return;
        }
        self.has_structured = true;
        match event["kind"].as_str().unwrap_or_default() {
            "cluster" => {
                let online = event["online"].as_u64().unwrap_or(0);
                let busy = event["busy"].as_u64().unwrap_or(0);
                let standby = event["standby"].as_u64().unwrap_or(0);
                let offline = event["offline"].as_u64().unwrap_or(0);
                let inflight = event["inflight"].as_u64().unwrap_or(0);
                self.voice.cluster_badge =
                    format_cluster_compact(online, busy, standby, offline, inflight);
                self.voice.cluster_short =
                    format_cluster_short(online, busy, standby, offline, inflight);
            }
            "asr" => {
                if let Some(mode) = event["mode"].as_str().map(str::trim).filter(|s| !s.is_empty()) {
                    self.voice.asr_mode = mode.to_owned();
                }
                if let Some(backend) = event["backend"]
                    .as_str()
                    .map(str::trim)
                    .filter(|s| !s.is_empty())
                {
                    self.voice.asr_backend = backend.to_owned();
                }
                if let Some(model) = event["model"]
                    .as_str()
                    .map(str::trim)
                    .filter(|s| !s.is_empty())
                {
                    self.voice.asr_model = model.to_owned();
                }
                if let Some(fallback) = event["fallback"].as_bool() {
                    self.voice.asr_fallback = fallback;
                }
                if let Some(ms) = event["duration_ms"].as_u64() {
                    self.voice.asr_duration_ms = Some(ms);
                }
                if matches!(self.stage_code.as_str(), "transcribing" | "asr_fallback")
                    && self.voice.asr_fallback
                {
                    self.stage_label = "Transcribing (fallback)".into();
                }
            }
            "tts" => {
                if let Some(tier) = event["tier"].as_str().map(str::trim).filter(|s| !s.is_empty()) {
                    self.voice.tts_tier = tier.to_owned();
                }
                if let Some(model) = event["model"]
                    .as_str()
                    .map(str::trim)
                    .filter(|s| !s.is_empty())
                {
                    self.voice.tts_model = model.to_owned();
                }
                if let Some(fallback) = event["fallback"].as_bool() {
                    self.voice.tts_fallback = fallback;
                }
            }
            "grant" => {
                if let Some(seconds) = event["seconds"]
                    .as_u64()
                    .or_else(|| event["seconds_left"].as_u64())
                {
                    self.voice.grant_seconds = Some(seconds);
                }
                if let Some(tier) = event["tts_tier"]
                    .as_str()
                    .map(str::trim)
                    .filter(|s| !s.is_empty())
                {
                    self.voice.grant_tts_tier = tier.to_owned();
                }
            }
            "route" => self.apply_route_event(event),
            "stage" => self.apply_stage_event(event),
            "finding" => {
                if let Some(text) = event["text"]
                    .as_str()
                    .or_else(|| event["finding"].as_str())
                    .or_else(|| event["summary"].as_str())
                    .filter(|s| !s.trim().is_empty())
                {
                    self.finding = text.trim().to_owned();
                }
            }
            "budget" => {
                if let Some(parsed) = TurnBudgetState::from_event(event) {
                    if self.tier.is_empty() && !parsed.power_tier.is_empty() {
                        self.tier.clone_from(&parsed.power_tier);
                    }
                    if self.surplus_w.is_none() && parsed.power_surplus_w.is_some() {
                        self.surplus_w = parsed.power_surplus_w;
                    }
                    let gauge = parsed
                        .usage_pct
                        .or_else(|| {
                            (parsed.context_window > 0).then(|| {
                                (parsed.used_tokens as f64 * 100.0) / parsed.context_window as f64
                            })
                        })
                        .map(|pct| {
                            let tone = if pct >= 85.0 {
                                MeterTone::BudgetHigh
                            } else if pct >= 65.0 {
                                MeterTone::BudgetWarn
                            } else {
                                MeterTone::Budget
                            };
                            ((pct / 100.0).clamp(0.04, 1.0), tone)
                        });
                    self.surface.set_micro_gauge(gauge);
                    self.budget_state = Some(parsed);
                }
            }
            "draft" if self.stage_code != "writing" => {
                self.stage_code = "streaming".into();
                self.stage_label = "Streaming answer".into();
            }
            _ => {}
        }
        self.refresh_labels(now);
    }

    fn apply_route_event(&mut self, event: &Value) {
        if let Some(m) = event["model"].as_str().filter(|s| !s.is_empty()) {
            self.model = m.to_owned();
        }
        if let Some(c) = event["channel"].as_str().filter(|s| !s.is_empty()) {
            self.channel = c.to_owned();
        }
        if let Some(p) = event["pool"].as_str().filter(|s| !s.is_empty()) {
            self.voice.route_pool = p.to_owned();
        }
        if let Some(t) = event["tier"].as_str().filter(|s| !s.is_empty()) {
            self.tier = t.to_owned();
        }
        if let Some(w) = event["warm"].as_bool() {
            self.warm = Some(w);
        }
        if let Some(phase) = event["phase"].as_str() {
            self.voice.route_phase = phase.trim().to_owned();
        }
        if let Some(s) = event["surplus_w"].as_f64().or_else(|| {
            event["surplus_w"]
                .as_str()
                .and_then(|v| v.parse::<f64>().ok())
        }) {
            self.surplus_w = Some(s);
        }
        if let Some(items) = event["rejected"].as_array() {
            self.rejected = items
                .iter()
                .filter_map(Value::as_str)
                .map(str::to_owned)
                .collect();
        }
        let waking = self.voice.route_phase == "waking" || self.warm == Some(false);
        let waking_target = if self.channel.is_empty() {
            "worker"
        } else {
            &self.channel
        };
        if self.voice.route_phase == "waking"
            && matches!(
                self.stage_code.as_str(),
                "admitting" | "routing" | "thinking" | "waking"
            )
        {
            self.stage_code = "waking".into();
            self.stage_label = format!("Waking {waking_target} (cold start)");
        } else if self.voice.route_phase == "generating"
            && matches!(self.stage_code.as_str(), "admitting" | "routing" | "waking")
        {
            self.stage_code = "thinking".into();
            self.stage_label = if self.voice_mode {
                "Thinking".into()
            } else {
                "Thinking on worker".into()
            };
        } else if self.stage_code == "admitting"
            || (self.voice_mode && self.stage_code == "thinking" && waking)
        {
            if waking {
                self.stage_code = "waking".into();
                self.stage_label = format!("Waking {waking_target} (cold start)");
            } else if self.stage_code == "admitting" {
                self.stage_code = "thinking".into();
                self.stage_label = "Thinking on worker".into();
            }
        }
    }

    fn apply_stage_event(&mut self, event: &Value) {
        let stage = event["stage"].as_str().unwrap_or("thinking");
        self.stage_code = stage.to_owned();
        if stage == "asr_fallback" {
            self.voice.asr_fallback = true;
        } else if stage == "tts_fallback" {
            self.voice.tts_fallback = true;
        }
        if let (Some(done), Some(total)) = (event["done"].as_u64(), event["total"].as_u64()) {
            self.sections_done = Some((done, total));
        }
        let tool = event["tool"].as_str().unwrap_or_default();
        let custom = event["label"]
            .as_str()
            .or_else(|| event["detail"].as_str())
            .unwrap_or_default()
            .trim();
        self.stage_label = if !custom.is_empty() {
            custom.trim_end_matches('…').trim().to_owned()
        } else {
            match (stage, tool) {
                ("transcribing", _) => "Transcribing".into(),
                ("asr_fallback", _) => "Transcribing (fallback)".into(),
                ("speaking", _) => "Speaking".into(),
                ("tts_fallback", _) => "Speaking (fallback)".into(),
                ("admitting" | "routing", _) => "Routing via Powergate".into(),
                ("waking", _) => {
                    let target = if self.channel.is_empty() {
                        "worker"
                    } else {
                        &self.channel
                    };
                    format!("Waking {target} (cold start)")
                }
                ("thinking", _) => "Thinking".into(),
                ("tool", name) => tool_stage_label(name),
                ("processing", _) => "Synthesizing findings".into(),
                ("outline", _) => "Planning dossier outline".into(),
                ("writing", _) => {
                    if let Some((done, total)) = self.sections_done {
                        format!(
                            "Writing section {} of {total}",
                            (done + 1).min(total.max(1))
                        )
                    } else {
                        "Writing answer".into()
                    }
                }
                ("streaming", _) => "Streaming answer".into(),
                _ => "Working".into(),
            }
        };
    }

    pub fn draft_speaker(&self, base: &str) -> String {
        let mut parts = vec![base.to_owned()];
        if !self.model.is_empty() {
            parts.push(self.model.clone());
        }
        if !self.channel.is_empty() && self.channel != "default" {
            parts.push(self.channel.clone());
        }
        parts.push("Live".into());
        parts.join(" · ")
    }

    fn voice_badge_candidates(&self, secs: f64) -> Vec<String> {
        let location = match (
            !self.channel.is_empty() && self.channel != "default",
            !self.model.is_empty(),
        ) {
            (true, true) => format!("{} · {}", self.channel, self.model),
            (false, true) => self.model.clone(),
            (true, false) => self.channel.clone(),
            (false, false) => String::new(),
        };
        let mut candidates = Vec::with_capacity(4);
        if !location.is_empty() && !self.voice.cluster_short.is_empty() {
            candidates.push(format!("{location} · {} · {secs:.1}s", self.voice.cluster_short));
        }
        if !location.is_empty() {
            candidates.push(format!("{location} · {secs:.1}s"));
        }
        if !self.voice.cluster_badge.is_empty() {
            candidates.push(format!("{} · {secs:.1}s", self.voice.cluster_badge));
        }
        if !self.voice.cluster_short.is_empty()
            && self.voice.cluster_short != self.voice.cluster_badge
        {
            candidates.push(format!("{} · {secs:.1}s", self.voice.cluster_short));
        }
        candidates.push(format!("Voice · {secs:.1}s"));
        candidates
    }

    fn ask_badge_candidates(&self, secs: f64) -> Vec<String> {
        let has_ch = !self.channel.is_empty() && self.channel != "default";
        let has_m = !self.model.is_empty();
        let mut candidates = Vec::with_capacity(4);
        match (has_ch, has_m) {
            (true, true) => {
                candidates.push(format!("{} · {} · {secs:.1}s", self.channel, self.model));
                candidates.push(format!("{} · {secs:.1}s", self.model));
                candidates.push(format!("{} · {secs:.1}s", self.channel));
            }
            (false, true) => candidates.push(format!("{} · {secs:.1}s", self.model)),
            (true, false) => candidates.push(format!("{} · {secs:.1}s", self.channel)),
            (false, false) => candidates.push(format!("Powergate · {secs:.1}s")),
        }
        candidates.push(format!("{secs:.1}s"));
        candidates
    }

    fn refresh_labels(&self, now: std::time::Instant) {
        let secs = self
            .started
            .map_or(0.0, |t| now.saturating_duration_since(t).as_secs_f64());
        let headline_ns = string(&self.stage_label);
        self.headline.setStringValue(&headline_ns);
        self.headline.setToolTip(Some(&headline_ns));

        let bounds = self.surface.frame();
        let avail_width = if bounds.size.width > 1.0 {
            bounds.size.width
        } else {
            CONTENT
        };
        let max_badge = (avail_width * 0.58).floor().max(96.0);
        let badge_candidates = if self.voice_mode {
            self.voice_badge_candidates(secs)
        } else {
            self.ask_badge_candidates(secs)
        };
        let badge_text = pick_fitting_candidate(&self.badge, &badge_candidates, max_badge);
        let badge_ns = string(&badge_text);
        self.badge.setStringValue(&badge_ns);
        let mut badge_tip_parts = vec![badge_text];
        if self.voice_mode {
            if !self.voice.cluster_badge.is_empty() {
                badge_tip_parts.push(format!("Fleet: {}", self.voice.cluster_badge));
            }
            if let Some(grant_s) = self.voice.grant_seconds.filter(|s| *s > 0) {
                let mins = (grant_s / 60).max(1);
                badge_tip_parts.push(format!("Voice grant: {mins} min"));
            }
        }
        self.badge
            .setToolTip(Some(&string(&badge_tip_parts.join("\n"))));

        let detail_max = (avail_width - 24.0).max(40.0);
        let (step_line, full_pipeline) = if self.voice_mode {
            let candidates = self.voice.pipeline_candidates(
                &self.stage_code,
                &self.channel,
                &self.model,
                self.warm,
                &self.finding,
            );
            let full = candidates.first().cloned().unwrap_or_default();
            let chosen = pick_fitting_candidate(&self.detail, &candidates, detail_max);
            (chosen, full)
        } else {
            let line = self.ask_detail_line();
            (line.clone(), line)
        };
        let detail_ns = string(&step_line);
        self.detail.setStringValue(&detail_ns);
        let mut tip_lines = vec![full_pipeline];
        if self.voice_mode && !self.finding.is_empty() {
            tip_lines.push(format!("Finding: {}", self.finding));
        }
        if let Some(ms) = self.voice.asr_duration_ms.filter(|_| self.voice_mode) {
            tip_lines.push(format!("ASR: {ms} ms"));
        }
        if let Some(w) = self.surplus_w.filter(|_| self.voice_mode) {
            tip_lines.push(format!("Solar surplus: {w:+.0} W"));
        }
        if !self.rejected.is_empty() {
            tip_lines.push(format!("Skipped: {}", self.rejected.join(", ")));
        }
        self.detail
            .setToolTip(Some(&string(&tip_lines.join("\n"))));

        if let Some(budget_state) = &self.budget_state {
            let candidates = budget_state.candidates();
            let chosen = pick_fitting_candidate(&self.budget, &candidates, detail_max);
            let budget_ns = string(&chosen);
            self.budget.setStringValue(&budget_ns);
            self.budget.setToolTip(Some(&string(&budget_state.tooltip())));
            self.budget.setHidden(chosen.is_empty());
        } else {
            self.budget.setStringValue(&string(""));
            self.budget.setToolTip(None);
            self.budget.setHidden(true);
        }

        if bounds.size.width > 1.0 {
            let min_h = self.desired_height(ACTIVITY_CARD_HEIGHT);
            self.layout_inner(bounds.size.width, bounds.size.height.max(min_h));
        }
    }

    fn ask_detail_line(&self) -> String {
        if !self.finding.is_empty() {
            return format!("✓ {}", self.finding);
        }
        if !self.fallback_line.is_empty() {
            return self.fallback_line.clone();
        }
        let power_note = match self.surplus_w {
            Some(w) if w.abs() >= 1000.0 => format!(" ({:.1} kW)", w / 1000.0),
            Some(w) => format!(" ({:.0} W)", w),
            None => String::new(),
        };
        let warmth = match self.warm {
            Some(false) => "cold",
            Some(true) => "warm",
            None => "",
        };
        let worker_state = match (self.tier.is_empty(), warmth.is_empty()) {
            (true, true) => String::new(),
            (false, true) => format!(" ({})", self.tier),
            (true, false) => format!(" ({warmth})"),
            (false, false) => format!(" ({}, {warmth})", self.tier),
        };
        match self.stage_code.as_str() {
            "admitting" | "routing" => {
                format!("● Powergate{power_note}  ›  ○ Worker  ›  ○ Answer")
            }
            "waking" => {
                let target = if self.channel.is_empty() {
                    "worker"
                } else {
                    &self.channel
                };
                format!("✓ Powergate{power_note}  ›  ● Waking {target} (cold)  ›  ○ Answer")
            }
            "tool" => format!("✓ Powergate{power_note}  ›  ● Research{worker_state}  ›  ○ Answer"),
            "streaming" | "writing" => {
                format!("✓ Powergate{power_note}  ›  ✓ Worker{worker_state}  ›  ● Answer")
            }
            _ => format!("✓ Powergate{power_note}  ›  ● Worker{worker_state}  ›  ○ Answer"),
        }
    }

    fn layout_inner(&self, width: f64, height: f64) {
        self.canvas.setFrame(rect(0.0, 0.0, width, height));
        let show_budget = self.budget_state.is_some() && !self.budget.isHidden();
        let top_pad = if show_budget {
            ((height - 56.0) / 2.0).clamp(6.0, 10.0).floor()
        } else {
            ((height - 40.0) / 2.0).clamp(6.0, 11.0).floor()
        };
        self.spinner.setFrame(rect(12.0, top_pad + 1.0, 16.0, 16.0));
        let max_badge = (width * 0.58).floor().max(96.0);
        let badge_w = self.badge.fittingSize().width.ceil().min(max_badge);
        let badge_x = (width - 12.0 - badge_w).max(36.0);
        self.badge.setFrame(rect(badge_x, top_pad + 1.0, badge_w, 16.0));
        let head_w = (badge_x - 34.0 - 8.0).max(40.0);
        self.headline.setFrame(rect(34.0, top_pad, head_w, 18.0));
        let line_w = (width - 24.0).max(40.0);
        self.detail.setFrame(rect(12.0, top_pad + 21.0, line_w, 16.0));
        if show_budget {
            self.budget.setFrame(rect(12.0, top_pad + 40.0, line_w, 15.0));
        }
    }

    pub fn place_with_height(&self, x: f64, y: f64, width: f64, height: f64) {
        if !self.active {
            return;
        }
        self.surface.setFrame(rect(x, y, width, height));
        self.refresh_labels(std::time::Instant::now());
        if self.pending_reveal.replace(false) {
            fade_and_slide(&self.surface, 6.0);
        }
    }
}
