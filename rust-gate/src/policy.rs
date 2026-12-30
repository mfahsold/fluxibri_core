//! Energy policy for Fluxibri Powergate.
//!
//! Pure power-budget logic. No I/O, no clock, no environment.

use serde::{Deserialize, Serialize};

#[derive(Serialize, Deserialize, Clone, Debug)]
#[serde(default)]
pub struct Signals {
    pub pv_w: f64,
    pub load_w: f64,
    pub battery_soc: f64,
    pub battery_charge_w: f64,
    pub price_eur_kwh: Option<f64>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub grid_renewable_pct: Option<f64>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub grid_co2_g_kwh: Option<f64>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub surplus_price_eur_kwh: Option<f64>,
}

impl Default for Signals {
    fn default() -> Self {
        Signals {
            pv_w: 0.0,
            load_w: 120.0,
            battery_soc: 0.0,
            battery_charge_w: 0.0,
            price_eur_kwh: None,
            grid_renewable_pct: None,
            grid_co2_g_kwh: None,
            surplus_price_eur_kwh: None,
        }
    }
}

#[derive(Serialize, Deserialize, Clone, Debug)]
#[serde(default, deny_unknown_fields)]
pub struct Policy {
    pub reserve_w: f64,
    pub small_threshold_w: f64,
    pub large_threshold_w: f64,
    pub batch_threshold_w: f64,
    pub small_max_tokens: u32,
    pub large_max_tokens: u32,
    pub batch_max_tokens: u32,
    pub battery_floor: f64,
    pub battery_buffer: f64,
    pub cheap_price_eur_kwh: f64,
    pub allow_cheap_grid: bool,
    pub allow_green_grid: bool,
    pub green_grid_min_renewable_pct: f64,
    pub green_grid_max_co2_g_kwh: f64,
    pub green_grid_max_price_eur_kwh: f64,
    pub voice_min_surplus_w: f64,
    pub voice_draw_w: f64,
    pub voice_max_minutes: u32,
    pub voice_quality_draw_w: f64,
    pub voice_quality_min_surplus_w: f64,
    pub background_energy_budget_wh: f64,
    pub vision_min_surplus_w: f64,
    pub burst_min_surplus_w: f64,
    pub background_retry_after_s: u32,
    pub low_production_w: f64,
    pub interactive_retry_after_s: u32,
    pub scarcity_retry_after_s: u32,
    pub model3d_max_tokens: u32,
}

impl Default for Policy {
    fn default() -> Self {
        Policy {
            reserve_w: 100.0,
            small_threshold_w: 100.0,
            large_threshold_w: 450.0,
            batch_threshold_w: 900.0,
            small_max_tokens: 512,
            large_max_tokens: 2048,
            batch_max_tokens: 8192,
            battery_floor: 30.0,
            battery_buffer: 70.0,
            cheap_price_eur_kwh: 0.15,
            allow_cheap_grid: false,
            allow_green_grid: false,
            green_grid_min_renewable_pct: 75.0,
            green_grid_max_co2_g_kwh: 150.0,
            green_grid_max_price_eur_kwh: 0.05,
            voice_min_surplus_w: 300.0,
            voice_draw_w: 20.0,
            voice_max_minutes: 10,
            voice_quality_draw_w: 0.0,
            voice_quality_min_surplus_w: 0.0,
            background_energy_budget_wh: 0.0,
            vision_min_surplus_w: 150.0,
            burst_min_surplus_w: 500.0,
            background_retry_after_s: 900,
            low_production_w: 50.0,
            interactive_retry_after_s: 120,
            scarcity_retry_after_s: 300,
            model3d_max_tokens: 4096,
        }
    }
}

impl Policy {
    /// Every reason this policy would misbehave, in operator terms.
    pub fn validate(&self) -> Vec<String> {
        let mut problems = Vec::new();
        for value in [
            self.reserve_w,
            self.small_threshold_w,
            self.large_threshold_w,
            self.batch_threshold_w,
            self.battery_floor,
            self.battery_buffer,
            self.cheap_price_eur_kwh,
            self.green_grid_min_renewable_pct,
            self.green_grid_max_co2_g_kwh,
            self.green_grid_max_price_eur_kwh,
            self.voice_min_surplus_w,
            self.voice_draw_w,
            self.voice_quality_draw_w,
            self.voice_quality_min_surplus_w,
            self.background_energy_budget_wh,
            self.vision_min_surplus_w,
            self.burst_min_surplus_w,
            self.low_production_w,
        ] {
            if !value.is_finite() {
                problems.push("policy numbers must be finite".into());
                return problems;
            }
        }
        if self.reserve_w < 0.0 {
            problems.push("reserve_w must be >= 0".into());
        }
        for (name, value) in [
            ("small_threshold_w", self.small_threshold_w),
            ("large_threshold_w", self.large_threshold_w),
            ("batch_threshold_w", self.batch_threshold_w),
        ] {
            if value < 0.0 {
                problems.push(format!("{name} must be >= 0"));
            }
        }
        if !(self.small_threshold_w <= self.large_threshold_w
            && self.large_threshold_w <= self.batch_threshold_w)
        {
            problems.push("thresholds must ascend: small <= large <= batch".into());
        }
        if !(0.0..=100.0).contains(&self.battery_floor)
            || !(0.0..=100.0).contains(&self.battery_buffer)
        {
            problems.push("battery_floor and battery_buffer must be percentages 0-100".into());
        }
        if self.battery_floor > self.battery_buffer {
            problems.push("battery_floor must not exceed battery_buffer".into());
        }
        for (name, value) in [
            ("small_max_tokens", self.small_max_tokens),
            ("large_max_tokens", self.large_max_tokens),
            ("batch_max_tokens", self.batch_max_tokens),
            ("model3d_max_tokens", self.model3d_max_tokens),
        ] {
            if !(1..=32768).contains(&value) {
                problems.push(format!("{name} must be between 1 and 32768"));
            }
        }
        if self.cheap_price_eur_kwh < 0.0 {
            problems.push("cheap_price_eur_kwh must be >= 0".into());
        }
        if !(0.0..=100.0).contains(&self.green_grid_min_renewable_pct) {
            problems.push("green_grid_min_renewable_pct must be a percentage 0-100".into());
        }
        if self.green_grid_max_co2_g_kwh < 0.0 {
            problems.push("green_grid_max_co2_g_kwh must be >= 0".into());
        }
        for (name, value) in [
            ("voice_min_surplus_w", self.voice_min_surplus_w),
            ("voice_draw_w", self.voice_draw_w),
            ("voice_quality_draw_w", self.voice_quality_draw_w),
            (
                "voice_quality_min_surplus_w",
                self.voice_quality_min_surplus_w,
            ),
            ("vision_min_surplus_w", self.vision_min_surplus_w),
            ("burst_min_surplus_w", self.burst_min_surplus_w),
            ("low_production_w", self.low_production_w),
        ] {
            if value < 0.0 {
                problems.push(format!("{name} must be >= 0"));
            }
        }
        if self.voice_quality_draw_w > 0.0 && self.voice_quality_draw_w <= self.voice_draw_w {
            problems.push("voice_quality_draw_w must exceed voice_draw_w or be 0".into());
        }
        if self.voice_quality_min_surplus_w > 0.0 && self.voice_quality_draw_w <= 0.0 {
            problems.push(
                "voice_quality_min_surplus_w requires a positive voice_quality_draw_w".into(),
            );
        }
        if !(1..=120).contains(&self.voice_max_minutes) {
            problems.push("voice_max_minutes must be between 1 and 120".into());
        }
        if !(60..=7200).contains(&self.background_retry_after_s) {
            problems.push("background_retry_after_s must be between 60 and 7200".into());
        }
        if self.interactive_retry_after_s == 0 {
            problems.push("interactive_retry_after_s must be positive".into());
        }
        if self.scarcity_retry_after_s == 0 {
            problems.push("scarcity_retry_after_s must be positive".into());
        }
        if self.background_energy_budget_wh < 0.0 {
            problems.push("background_energy_budget_wh must be >= 0".into());
        }
        problems
    }

    /// Size an admitted lease from surplus left after other reservations.
    pub fn voice_allocation(
        &self,
        remaining_w: Option<f64>,
        adaptive_tts: bool,
    ) -> Option<(String, f64)> {
        if !self.voice_draw_w.is_finite()
            || self.voice_draw_w < 0.0
            || !self.voice_quality_draw_w.is_finite()
            || self.voice_quality_draw_w < 0.0
            || !self.voice_quality_min_surplus_w.is_finite()
            || self.voice_quality_min_surplus_w < 0.0
        {
            return None;
        }
        if let Some(remaining) = remaining_w {
            if !remaining.is_finite() {
                return None;
            }
        }
        let quality_floor = self
            .voice_quality_draw_w
            .max(self.voice_quality_min_surplus_w);
        if adaptive_tts
            && self.voice_quality_draw_w > 0.0
            && remaining_w.is_none_or(|remaining| remaining.is_finite() && remaining >= quality_floor)
        {
            return Some(("quality".into(), self.voice_quality_draw_w));
        }
        if let Some(remaining) = remaining_w {
            if !remaining.is_finite() || remaining < self.voice_draw_w {
                return None;
            }
        }
        Some((
            if adaptive_tts { "economy" } else { "standard" }.into(),
            self.voice_draw_w,
        ))
    }

    /// True when the incoming plant signals and reserve produce finite, physically valid inputs.
    pub fn signals_valid(&self, signals: &Signals) -> bool {
        let surplus = surplus_w(signals, self);
        [
            signals.pv_w,
            signals.load_w,
            signals.battery_soc,
            signals.battery_charge_w,
            self.reserve_w,
            surplus,
        ]
        .iter()
        .all(|value| value.is_finite())
            && signals.price_eur_kwh.is_none_or(f64::is_finite)
            && signals
                .grid_renewable_pct
                .is_none_or(|value| value.is_finite() && (0.0..=100.0).contains(&value))
            && signals
                .grid_co2_g_kwh
                .is_none_or(|value| value.is_finite() && value >= 0.0)
            && signals.surplus_price_eur_kwh.is_none_or(f64::is_finite)
            && signals.pv_w >= 0.0
            && signals.load_w >= 0.0
            && signals.battery_charge_w >= 0.0
            && (0.0..=100.0).contains(&signals.battery_soc)
            && self.reserve_w >= 0.0
    }

    pub fn solar_floor_w(&self, job_class: &str) -> f64 {
        if job_class == "background" {
            self.batch_threshold_w
        } else {
            self.small_threshold_w
        }
    }

    pub fn retry_after(&self, job_class: &str) -> u32 {
        if job_class == "background" {
            self.background_retry_after_s
        } else {
            self.interactive_retry_after_s
        }
    }

    /// Mark a decision stale: fail closed and reset the grant.
    pub fn with_signal_freshness(&self, decision: &Decision, stale: bool) -> Decision {
        if !stale {
            return decision.clone();
        }
        let mut updated = decision.clone();
        updated.allowed = false;
        updated.tier = "idle".into();
        updated.max_tokens = 0;
        updated.seconds = 0;
        updated.reason = "stale power signal".into();
        updated.retry_after_s = self.retry_after(&decision.job_class);
        updated
    }

    /// A vision turn is one expensive forward pass with its own threshold.
    pub fn decide_vision(&self, signals: &Signals, model: &str) -> Decision {
        let surplus = surplus_w(signals, self);
        let rounded = round_surplus(surplus);
        let valid = self.signals_valid(signals)
            && self.vision_min_surplus_w.is_finite()
            && self.vision_min_surplus_w >= 0.0
            && self.interactive_retry_after_s > 0;
        if !valid {
            return Decision {
                allowed: false,
                tier: "idle".into(),
                model: model.into(),
                max_tokens: 0,
                reason: "invalid power signal or model configuration".into(),
                retry_after_s: self.interactive_retry_after_s.max(1),
                surplus_w: rounded,
                seconds: 0,
                job_class: "interactive".into(),
            };
        }
        if surplus >= self.vision_min_surplus_w {
            Decision {
                allowed: true,
                tier: "vision".into(),
                model: model.into(),
                max_tokens: 0,
                reason: "surplus covers a vision turn".into(),
                retry_after_s: 0,
                surplus_w: rounded,
                seconds: 0,
                job_class: "interactive".into(),
            }
        } else {
            Decision {
                allowed: false,
                tier: "idle".into(),
                model: model.into(),
                max_tokens: 0,
                reason: "not enough surplus for vision".into(),
                retry_after_s: self.interactive_retry_after_s,
                surplus_w: rounded,
                seconds: 0,
                job_class: "interactive".into(),
            }
        }
    }

    /// Whether a voice session may start, and for how long.
    ///
    /// Battery buffer and cheap grid cannot fund minutes of continuous draw.
    pub fn decide_voice(&self, signals: &Signals, model: &str) -> Decision {
        let surplus = surplus_w(signals, self);
        let rounded = round_surplus(surplus);
        let valid = self.signals_valid(signals)
            && self.voice_min_surplus_w.is_finite()
            && self.voice_min_surplus_w >= 0.0
            && self.voice_draw_w.is_finite()
            && self.voice_draw_w >= 0.0
            && (1..=120).contains(&self.voice_max_minutes)
            && self.interactive_retry_after_s > 0
            && self.scarcity_retry_after_s > 0;
        if !valid {
            return Decision {
                allowed: false,
                tier: "idle".into(),
                model: model.into(),
                max_tokens: 0,
                reason: "invalid power signal or model configuration".into(),
                retry_after_s: self.interactive_retry_after_s.max(1),
                surplus_w: rounded,
                seconds: 0,
                job_class: "interactive".into(),
            };
        }
        let need = self.voice_min_surplus_w.max(self.voice_draw_w);
        if surplus >= need {
            Decision {
                allowed: true,
                tier: "voice".into(),
                model: model.into(),
                max_tokens: 0,
                reason: "surplus covers a voice session".into(),
                retry_after_s: 0,
                surplus_w: rounded,
                seconds: self.voice_max_minutes * 60,
                job_class: "interactive".into(),
            }
        } else {
            let retry = if surplus > 0.0 {
                self.interactive_retry_after_s
            } else {
                self.scarcity_retry_after_s
            };
            Decision {
                allowed: false,
                tier: "idle".into(),
                model: model.into(),
                max_tokens: 0,
                reason: format!(
                    "surplus {surplus:.0} W does not cover a {need:.0} W voice session"
                ),
                retry_after_s: retry,
                surplus_w: rounded,
                seconds: 0,
                job_class: "interactive".into(),
            }
        }
    }

    /// Whether one image render fits by draw and tier floor.
    pub fn decide_image(
        &self,
        signals: &Signals,
        model: &str,
        draw_w: f64,
        job_class: &str,
    ) -> Decision {
        let surplus = surplus_w(signals, self);
        let floor = self.solar_floor_w(job_class);
        let valid = self.signals_valid(signals)
            && draw_w.is_finite()
            && floor.is_finite()
            && floor >= 0.0;
        let allowed = valid && draw_w > 0.0 && surplus >= draw_w.max(floor);
        Decision {
            allowed,
            tier: if allowed {
                "image".into()
            } else {
                "idle".into()
            },
            model: model.into(),
            max_tokens: 0,
            reason: if !valid {
                "invalid power signal or model configuration".into()
            } else if allowed {
                "surplus covers image rendering".into()
            } else {
                "not enough surplus for image rendering".into()
            },
            retry_after_s: if allowed {
                0
            } else {
                self.retry_after(job_class).max(1)
            },
            surplus_w: round_surplus(surplus),
            seconds: 0,
            job_class: job_class.into(),
        }
    }

    /// True when opt-in green-grid admission passes with CO2 veto enforced.
    pub fn green_grid_admitted(&self, signals: &Signals) -> bool {
        if !self.allow_green_grid {
            return false;
        }
        let has_renewable = signals
            .grid_renewable_pct
            .is_some_and(|pct| pct >= self.green_grid_min_renewable_pct);
        let has_surplus_price = signals
            .surplus_price_eur_kwh
            .is_some_and(|price| price <= self.green_grid_max_price_eur_kwh);
        if !(has_renewable || has_surplus_price) {
            return false;
        }
        if signals
            .grid_co2_g_kwh
            .is_some_and(|co2| co2 > self.green_grid_max_co2_g_kwh)
        {
            return false;
        }
        true
    }

    pub fn decide(&self, signals: &Signals, job_class: &str) -> Decision {
        self.decide_with_models(signals, job_class, &Models::default())
    }

    /// Text admission with caller-supplied small and large model identities.
    pub fn decide_with_models(
        &self,
        signals: &Signals,
        job_class: &str,
        models: &Models,
    ) -> Decision {
        let surplus = signals.pv_w - signals.load_w - signals.battery_charge_w - self.reserve_w;
        let wait = if job_class == "background" {
            self.background_retry_after_s
        } else {
            self.interactive_retry_after_s
        };
        let valid = self.signals_valid(signals)
            && [
                self.small_threshold_w,
                self.large_threshold_w,
                self.batch_threshold_w,
                self.battery_floor,
                self.battery_buffer,
                self.cheap_price_eur_kwh,
                self.green_grid_min_renewable_pct,
                self.green_grid_max_co2_g_kwh,
                self.green_grid_max_price_eur_kwh,
                self.low_production_w,
            ]
            .iter()
            .all(|value| value.is_finite())
            && self.small_threshold_w >= 0.0
            && self.small_threshold_w <= self.large_threshold_w
            && self.large_threshold_w <= self.batch_threshold_w
            && (0.0..=100.0).contains(&self.battery_floor)
            && (self.battery_floor..=100.0).contains(&self.battery_buffer)
            && self.cheap_price_eur_kwh >= 0.0
            && (0.0..=100.0).contains(&self.green_grid_min_renewable_pct)
            && self.green_grid_max_co2_g_kwh >= 0.0
            && self.low_production_w >= 0.0
            && [
                self.small_max_tokens,
                self.large_max_tokens,
                self.batch_max_tokens,
            ]
            .iter()
            .all(|tokens| (1..=32768).contains(tokens))
            && (60..=7200).contains(&self.background_retry_after_s)
            && self.interactive_retry_after_s > 0
            && self.scarcity_retry_after_s > 0
            && !models.small.is_empty()
            && !models.large.is_empty();
        // JSON cannot represent non-finite floats. Report a conservative,
        // finite zero instead of passing an invalid signal into an allowance.
        let rounded = round_surplus(surplus);
        let decision = |allowed: bool,
                        tier: &str,
                        model: &str,
                        max_tokens: u32,
                        reason: &str,
                        retry_after_s: u32| Decision {
            allowed,
            tier: tier.into(),
            model: model.into(),
            max_tokens,
            reason: reason.into(),
            retry_after_s,
            surplus_w: rounded,
            seconds: 0,
            job_class: job_class.into(),
        };
        if !valid {
            return decision(
                false,
                "idle",
                &models.small,
                0,
                "invalid power signal or model configuration",
                wait,
            );
        }
        if job_class == "background" {
            return if surplus >= self.batch_threshold_w {
                decision(
                    true,
                    "large",
                    &models.large,
                    self.batch_max_tokens,
                    "background: surplus pays for a batch run",
                    0,
                )
            } else {
                decision(
                    false,
                    "idle",
                    &models.small,
                    0,
                    "background job waits for batch surplus",
                    wait,
                )
            };
        }
        if surplus >= self.batch_threshold_w {
            decision(
                true,
                "large",
                &models.large,
                self.batch_max_tokens,
                "surplus covers a batch run",
                0,
            )
        } else if surplus >= self.large_threshold_w {
            decision(
                true,
                "large",
                &models.large,
                self.large_max_tokens,
                "surplus covers the large model",
                0,
            )
        } else if surplus >= self.small_threshold_w {
            decision(
                true,
                "small",
                &models.small,
                self.small_max_tokens,
                "surplus covers the small model",
                0,
            )
        } else if signals.battery_soc >= self.battery_buffer {
            decision(
                true,
                "small",
                &models.small,
                self.small_max_tokens,
                "battery buffer above threshold",
                0,
            )
        } else if self.green_grid_admitted(signals) {
            decision(
                true,
                "small",
                &models.small,
                self.small_max_tokens,
                "green_grid",
                0,
            )
        } else if self.allow_cheap_grid
            && signals
                .price_eur_kwh
                .is_some_and(|price| price <= self.cheap_price_eur_kwh)
        {
            decision(
                true,
                "small",
                &models.small,
                self.small_max_tokens,
                "cheap grid tariff",
                0,
            )
        } else if signals.battery_soc < self.battery_floor && signals.pv_w < self.low_production_w {
            decision(
                false,
                "idle",
                &models.small,
                0,
                "no production, battery below floor",
                self.scarcity_retry_after_s,
            )
        } else {
            decision(false, "idle", &models.small, 0, "not enough surplus", wait)
        }
    }
}

/// Power free for inference: production minus house, battery and reserve.
pub fn surplus_w(signals: &Signals, policy: &Policy) -> f64 {
    signals.pv_w - signals.load_w - signals.battery_charge_w - policy.reserve_w
}

fn round_surplus(surplus: f64) -> f64 {
    if surplus.is_finite() {
        format!("{surplus:.1}").parse().unwrap_or(0.0)
    } else {
        0.0
    }
}

/// Machine-readable code for a power refusal, stable across wording.
pub fn refusal_code(reason: &str) -> &'static str {
    let text = reason.to_lowercase();
    if text.contains("stale") {
        return "stale_signal";
    }
    if text.contains("background") && text.contains("wait") {
        return "background_wait";
    }
    if ["surplus", "production", "battery", "tariff", "grid"]
        .iter()
        .any(|marker| text.contains(marker))
    {
        return "insufficient_surplus";
    }
    "power_deferred"
}

/// Default tier model identities; callers should pass their configured
/// model identities to `decide_with_models`.
#[derive(Serialize, Deserialize, Clone, Debug)]
#[serde(default)]
pub struct Models {
    pub small: String,
    pub large: String,
}

impl Default for Models {
    fn default() -> Self {
        Self {
            small: "small".into(),
            large: "large".into(),
        }
    }
}

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct Decision {
    pub allowed: bool,
    pub tier: String,
    pub model: String,
    pub max_tokens: u32,
    pub reason: String,
    pub retry_after_s: u32,
    pub surplus_w: f64,
    pub seconds: u32,
    pub job_class: String,
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn unknown_policy_fields_are_rejected() {
        assert!(
            serde_json::from_str::<Policy>(r#"{"reserve_w": 100, "reserve_typo": 1}"#).is_err()
        );
    }

    #[test]
    fn text_decisions_match_policy_golden_cases() {
        // Golden contract matrix with Policy(allow_cheap_grid=True) and fixture models.
        let p = Policy {
            allow_cheap_grid: true,
            ..Default::default()
        };
        let models = Models {
            small: "small-id".into(),
            large: "large-id".into(),
        };
        let cases = [
            (
                1100.,
                0.,
                None,
                "interactive",
                true,
                "large",
                "large-id",
                8192,
                "surplus covers a batch run",
                0,
                900.,
            ),
            (
                650.,
                0.,
                None,
                "interactive",
                true,
                "large",
                "large-id",
                2048,
                "surplus covers the large model",
                0,
                450.,
            ),
            (
                300.,
                0.,
                None,
                "interactive",
                true,
                "small",
                "small-id",
                512,
                "surplus covers the small model",
                0,
                100.,
            ),
            (
                0.,
                70.,
                None,
                "interactive",
                true,
                "small",
                "small-id",
                512,
                "battery buffer above threshold",
                0,
                -200.,
            ),
            (
                0.,
                0.,
                Some(0.15),
                "interactive",
                true,
                "small",
                "small-id",
                512,
                "cheap grid tariff",
                0,
                -200.,
            ),
            (
                0.,
                0.,
                None,
                "interactive",
                false,
                "idle",
                "small-id",
                0,
                "no production, battery below floor",
                300,
                -200.,
            ),
            (
                200.,
                40.,
                None,
                "interactive",
                false,
                "idle",
                "small-id",
                0,
                "not enough surplus",
                120,
                0.,
            ),
            (
                1100.,
                0.,
                None,
                "background",
                true,
                "large",
                "large-id",
                8192,
                "background: surplus pays for a batch run",
                0,
                900.,
            ),
            (
                1099.,
                99.,
                Some(0.),
                "background",
                false,
                "idle",
                "small-id",
                0,
                "background job waits for batch surplus",
                900,
                899.,
            ),
        ];
        for (pv, soc, price, job, allowed, tier, model, tokens, reason, retry, surplus) in cases {
            let s = Signals {
                pv_w: pv,
                load_w: 100.,
                battery_soc: soc,
                price_eur_kwh: price,
                ..Default::default()
            };
            let got = serde_json::to_value(p.decide_with_models(&s, job, &models)).unwrap();
            assert_eq!(
                got,
                json!({"allowed":allowed,"tier":tier,"model":model,"max_tokens":tokens,
                "reason":reason,"retry_after_s":retry,"surplus_w":surplus,"seconds":0,"job_class":job})
            );
        }
    }

    #[test]
    fn invalid_numbers_and_configuration_refuse_with_finite_output() {
        let p = Policy::default();
        for s in [
            Signals {
                pv_w: f64::NAN,
                battery_soc: 100.,
                ..Default::default()
            },
            Signals {
                pv_w: f64::INFINITY,
                ..Default::default()
            },
            Signals {
                battery_charge_w: f64::NEG_INFINITY,
                ..Default::default()
            },
            Signals {
                price_eur_kwh: Some(f64::NAN),
                battery_soc: 100.,
                ..Default::default()
            },
            Signals {
                pv_w: f64::MAX,
                load_w: -f64::MAX,
                ..Default::default()
            },
        ] {
            let result = p.decide(&s, "background");
            assert!(!result.allowed);
            assert_eq!(result.retry_after_s, 900);
            assert!(result.surplus_w.is_finite());
            assert!(serde_json::to_string(&result).is_ok());
        }
        let malformed = Policy {
            small_threshold_w: -1.,
            ..Default::default()
        };
        assert!(
            !malformed
                .decide(
                    &Signals {
                        pv_w: 5000.,
                        ..Default::default()
                    },
                    "interactive"
                )
                .allowed
        );
    }

    #[test]
    fn invalid_physical_signals_never_allow_battery_or_cheap_grid() {
        let p = Policy {
            allow_cheap_grid: true,
            ..Default::default()
        };
        let valid = Signals {
            pv_w: 0.0,
            load_w: 0.0,
            battery_soc: 80.0,
            battery_charge_w: 0.0,
            price_eur_kwh: Some(-0.2),
            ..Default::default()
        };
        for invalid in [
            Signals {
                pv_w: -0.1,
                ..valid.clone()
            },
            Signals {
                load_w: -0.1,
                ..valid.clone()
            },
            Signals {
                battery_charge_w: -0.1,
                ..valid.clone()
            },
            Signals {
                battery_soc: -0.1,
                ..valid.clone()
            },
            Signals {
                battery_soc: 100.1,
                ..valid.clone()
            },
        ] {
            for class in ["interactive", "background"] {
                let result = p.decide(&invalid, class);
                assert!(!result.allowed);
                assert_eq!(result.tier, "idle");
                assert_eq!(result.max_tokens, 0);
            }
        }
        let cheap = Signals {
            battery_soc: 0.0,
            ..valid
        };
        let decision = p.decide(&cheap, "interactive");
        assert!(decision.allowed);
        assert_eq!(decision.reason, "cheap grid tariff");
    }

    #[test]
    fn test_solar_floor() {
        let p = Policy::default();
        assert_eq!(p.solar_floor_w("interactive"), 100.0);
        assert_eq!(p.solar_floor_w("background"), 900.0);
    }

    #[test]
    fn test_decide_allowed_large() {
        let defaults = Models::default();
        assert_eq!(defaults.small, "small");
        assert_eq!(defaults.large, "large");
        let p = Policy::default();
        let s = Signals {
            pv_w: 1000.0,
            load_w: 100.0,
            ..Default::default()
        };
        let d = p.decide(&s, "interactive");
        assert!(d.allowed);
        assert_eq!(d.tier, "large");
        assert_eq!(d.model, "large");
    }

    #[test]
    fn test_decide_refused() {
        let p = Policy::default();
        let s = Signals {
            pv_w: 50.0,
            load_w: 100.0,
            ..Default::default()
        };
        let d = p.decide(&s, "interactive");
        assert!(!d.allowed);
    }

    #[test]
    fn burst_min_surplus_w_defaults_and_validates() {
        assert_eq!(Policy::default().burst_min_surplus_w, 500.0);
        for (raw, expected) in [
            (r#"{}"#, 500.0),
            (r#"{"burst_min_surplus_w": 0}"#, 0.0),
            (r#"{"burst_min_surplus_w": 725.5}"#, 725.5),
        ] {
            let policy: Policy = serde_json::from_str(raw).unwrap();
            assert_eq!(policy.burst_min_surplus_w, expected);
            assert!(policy.validate().is_empty(), "{raw}");
        }
        for bad in [
            Policy {
                burst_min_surplus_w: -0.1,
                ..Default::default()
            },
            Policy {
                burst_min_surplus_w: f64::NAN,
                ..Default::default()
            },
            Policy {
                burst_min_surplus_w: f64::INFINITY,
                ..Default::default()
            },
            Policy {
                burst_min_surplus_w: f64::NEG_INFINITY,
                ..Default::default()
            },
        ] {
            assert!(!bad.validate().is_empty());
        }
        for bad_json in [
            r#"{"burst_min_surplus_w": null}"#,
            r#"{"burst_min_surplus_w": "500"}"#,
            r#"{"burst_min_surplus_w": true}"#,
            r#"{"burst_min_surplus_w": []}"#,
        ] {
            assert!(serde_json::from_str::<Policy>(bad_json).is_err(), "{bad_json}");
        }
    }

    #[test]
    fn green_grid_policy_admission_co2_veto_and_validation() {
        let defaults = Policy::default();
        assert!(!defaults.allow_green_grid);
        assert_eq!(defaults.green_grid_min_renewable_pct, 75.0);
        assert_eq!(defaults.green_grid_max_co2_g_kwh, 150.0);
        assert_eq!(defaults.green_grid_max_price_eur_kwh, 0.05);

        // v1 serialization omits absent v2 fields; present fields appear.
        let v1_json = serde_json::to_value(Signals::default()).unwrap();
        assert!(v1_json.get("grid_renewable_pct").is_none());
        assert!(v1_json.get("grid_co2_g_kwh").is_none());
        assert!(v1_json.get("surplus_price_eur_kwh").is_none());
        let v2_json = serde_json::to_value(Signals {
            grid_renewable_pct: Some(85.0),
            surplus_price_eur_kwh: Some(-0.05),
            ..Default::default()
        })
        .unwrap();
        assert_eq!(v2_json["grid_renewable_pct"], 85.0);
        assert_eq!(v2_json["surplus_price_eur_kwh"], -0.05);
        assert!(v2_json.get("grid_co2_g_kwh").is_none());

        let dark_clean = Signals {
            pv_w: 0.0,
            load_w: 120.0,
            battery_soc: 10.0,
            surplus_price_eur_kwh: Some(-0.05),
            grid_co2_g_kwh: Some(120.0),
            ..Default::default()
        };
        assert!(!defaults.decide(&dark_clean, "interactive").allowed);

        let enabled = Policy {
            allow_green_grid: true,
            ..Default::default()
        };
        let admitted = enabled.decide(&dark_clean, "interactive");
        assert!(admitted.allowed);
        assert_eq!(admitted.tier, "small");
        assert_eq!(admitted.max_tokens, enabled.small_max_tokens);
        assert_eq!(admitted.reason, "green_grid");
        assert!(!enabled.decide(&dark_clean, "background").allowed);
        assert!(!enabled.decide_vision(&dark_clean, "vision").allowed);
        assert!(!enabled.decide_voice(&dark_clean, "voice").allowed);

        // CO2 veto overrides negative spot price and high renewable share.
        let dirty = Signals {
            grid_renewable_pct: Some(95.0),
            surplus_price_eur_kwh: Some(-0.10),
            grid_co2_g_kwh: Some(150.1),
            ..dark_clean.clone()
        };
        assert!(!enabled.decide(&dirty, "interactive").allowed);

        // CO2-only without positive renewable or surplus price refuses.
        let co2_only = Signals {
            pv_w: 0.0,
            load_w: 120.0,
            grid_co2_g_kwh: Some(30.0),
            ..Default::default()
        };
        assert!(!enabled.decide(&co2_only, "interactive").allowed);

        // Direct invalid v2 signals fail closed.
        for invalid in [
            Signals {
                grid_renewable_pct: Some(100.1),
                ..Default::default()
            },
            Signals {
                grid_renewable_pct: Some(-1.0),
                ..Default::default()
            },
            Signals {
                grid_co2_g_kwh: Some(-0.1),
                ..Default::default()
            },
            Signals {
                surplus_price_eur_kwh: Some(f64::NAN),
                ..Default::default()
            },
        ] {
            assert!(!enabled.decide(&invalid, "interactive").allowed);
        }

        // Policy validation rejects out-of-range and non-finite bounds.
        let neg_max_price: Policy =
            serde_json::from_str(r#"{"allow_green_grid":true,"green_grid_max_price_eur_kwh":-0.02}"#)
                .unwrap();
        assert!(neg_max_price.validate().is_empty());
        for bad in [
            Policy {
                green_grid_min_renewable_pct: -0.1,
                ..Default::default()
            },
            Policy {
                green_grid_min_renewable_pct: 100.1,
                ..Default::default()
            },
            Policy {
                green_grid_min_renewable_pct: f64::NAN,
                ..Default::default()
            },
            Policy {
                green_grid_max_co2_g_kwh: -0.1,
                ..Default::default()
            },
            Policy {
                green_grid_max_price_eur_kwh: f64::INFINITY,
                ..Default::default()
            },
        ] {
            assert!(!bad.validate().is_empty());
        }
    }

    #[test]
    fn nan_and_negative_inputs_fail_closed_across_all_policy_helpers() {
        let policy = Policy {
            voice_quality_draw_w: 40.0,
            voice_quality_min_surplus_w: 200.0,
            ..Default::default()
        };
        assert_eq!(policy.voice_allocation(Some(f64::NAN), false), None);
        assert_eq!(policy.voice_allocation(Some(f64::NAN), true), None);
        assert_eq!(policy.voice_allocation(Some(f64::INFINITY), true), None);
        assert_eq!(policy.voice_allocation(Some(f64::NEG_INFINITY), false), None);

        let negative_load = Signals {
            pv_w: 1000.0,
            load_w: -50.0,
            battery_soc: 80.0,
            ..Default::default()
        };
        let nan_pv = Signals {
            pv_w: f64::NAN,
            load_w: 100.0,
            battery_soc: 80.0,
            ..Default::default()
        };
        for bad_signals in [&negative_load, &nan_pv] {
            assert!(!policy.decide(bad_signals, "interactive").allowed);
            assert!(!policy.decide_vision(bad_signals, "vision").allowed);
            assert!(!policy.decide_voice(bad_signals, "voice").allowed);
            assert!(!policy.decide_image(bad_signals, "image", 50.0, "interactive").allowed);
        }
        let good = Signals {
            pv_w: 1200.0,
            load_w: 100.0,
            battery_soc: 80.0,
            ..Default::default()
        };
        assert!(!policy.decide_image(&good, "image", f64::NAN, "interactive").allowed);
        assert!(!policy.decide_image(&good, "image", f64::INFINITY, "interactive").allowed);
    }
}
