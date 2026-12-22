//! Energy policy — port of powergate/policy.py
//!
//! Pure power-budget logic. No I/O, no clock, no environment.

use serde::{Deserialize, Serialize};

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct Signals {
    pub pv_w: f64,
    pub load_w: f64,
    pub battery_soc: f64,
    pub battery_charge_w: f64,
    pub price_eur_kwh: Option<f64>,
}

impl Default for Signals {
    fn default() -> Self {
        Signals {
            pv_w: 0.0,
            load_w: 120.0,
            battery_soc: 0.0,
            battery_charge_w: 0.0,
            price_eur_kwh: None,
        }
    }
}

#[derive(Serialize, Deserialize, Clone, Debug)]
#[serde(default)]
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
    pub voice_min_surplus_w: f64,
    pub voice_draw_w: f64,
    pub voice_max_minutes: u32,
    pub voice_quality_draw_w: f64,
    pub voice_quality_min_surplus_w: f64,
    pub background_energy_budget_wh: f64,
    pub vision_min_surplus_w: f64,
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
            voice_min_surplus_w: 300.0,
            voice_draw_w: 20.0,
            voice_max_minutes: 10,
            voice_quality_draw_w: 0.0,
            voice_quality_min_surplus_w: 0.0,
            background_energy_budget_wh: 0.0,
            vision_min_surplus_w: 150.0,
            background_retry_after_s: 900,
            low_production_w: 50.0,
            interactive_retry_after_s: 120,
            scarcity_retry_after_s: 300,
            model3d_max_tokens: 4096,
        }
    }
}

impl Policy {
    pub fn solar_floor_w(&self, job_class: &str) -> f64 {
        if job_class == "background" {
            self.batch_threshold_w
        } else {
            self.small_threshold_w
        }
    }

    pub fn decide(&self, signals: &Signals, job_class: &str) -> Decision {
        let surplus = signals.pv_w - signals.load_w - signals.battery_charge_w;
        let available = surplus - self.reserve_w;

        let tier = if available >= self.large_threshold_w as f64 {
            "large"
        } else if available >= self.small_threshold_w as f64 {
            "small"
        } else {
            "idle"
        };

        let allowed = available >= self.solar_floor_w(job_class);
        let max_tokens = match tier {
            "large" => self.large_max_tokens,
            "small" => self.small_max_tokens,
            _ => 0,
        };

        let retry_after = if !allowed {
            if signals.pv_w < self.low_production_w {
                self.scarcity_retry_after_s
            } else {
                self.interactive_retry_after_s
            }
        } else {
            0
        };

        Decision {
            allowed,
            tier: tier.to_string(),
            model: String::new(), // Model selection is the gate's job
            max_tokens,
            reason: if allowed {
                format!("surplus covers a {} run", job_class)
            } else {
                "power insufficient".to_string()
            },
            retry_after_s: retry_after,
            surplus_w: available,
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
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_solar_floor() {
        let p = Policy::default();
        assert_eq!(p.solar_floor_w("interactive"), 100.0);
        assert_eq!(p.solar_floor_w("background"), 900.0);
    }

    #[test]
    fn test_decide_allowed_large() {
        let p = Policy::default();
        let s = Signals { pv_w: 1000.0, load_w: 100.0, ..Default::default() };
        let d = p.decide(&s, "interactive");
        assert!(d.allowed);
        assert_eq!(d.tier, "large");
    }

    #[test]
    fn test_decide_refused() {
        let p = Policy::default();
        let s = Signals { pv_w: 50.0, load_w: 100.0, ..Default::default() };
        let d = p.decide(&s, "interactive");
        assert!(!d.allowed);
    }
}
