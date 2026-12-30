//! Fleet scheduler for Fluxibri Powergate.
//!
//! Pure decision logic plus the latency tracker, aligned with the Lean 4
//! verification in verification/FleetDispatch.lean.

use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use std::sync::Mutex;

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
#[serde(default)]
pub struct Worker {
    pub id: i32,
    #[serde(alias = "hostGroup")]
    pub host_group: i32,
    #[serde(alias = "capabilityOk")]
    pub capability_ok: bool,
    pub online: bool,
    #[serde(alias = "activeSlots")]
    pub active_slots: i32,
    #[serde(alias = "maxSlots")]
    pub max_slots: i32,
    #[serde(alias = "drawW")]
    pub draw_w: i32,
    #[serde(alias = "additionalW")]
    pub additional_w: i32,
    #[serde(alias = "onDemand")]
    pub on_demand: bool,
    #[serde(alias = "backendRunning")]
    pub backend_running: bool,
    #[serde(alias = "hostImageBusy")]
    pub host_image_busy: bool,
    #[serde(alias = "hostVoiceYield")]
    pub host_voice_yield: bool,
    #[serde(alias = "hostAnyBusy")]
    pub host_any_busy: bool,
    #[serde(alias = "qualityRank")]
    pub quality_rank: i32,
    #[serde(alias = "latencyBucket")]
    pub latency_bucket: i32,
}

impl Default for Worker {
    fn default() -> Self {
        Worker {
            id: 0,
            host_group: 0,
            capability_ok: true,
            online: true,
            active_slots: 0,
            max_slots: 1,
            draw_w: 0,
            additional_w: 0,
            on_demand: false,
            backend_running: false,
            host_image_busy: false,
            host_voice_yield: false,
            host_any_busy: false,
            quality_rank: 0,
            latency_bucket: 0,
        }
    }
}

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq, Default)]
#[serde(default)]
pub struct DispatchRequest {
    #[serde(alias = "isImage")]
    pub is_image: bool,
    pub metered: bool,
    pub single: bool,
    #[serde(alias = "availableW")]
    pub available_w: i64,
    #[serde(alias = "reservedW")]
    pub reserved_w: i64,
    #[serde(alias = "anyActive")]
    pub any_active: bool,
    pub ordered: bool,
}

/// Hard safety predicate — mirrors `FleetDispatch.eligible` in Lean 4.
pub fn eligible(req: &DispatchRequest, worker: &Worker) -> bool {
    if !worker.capability_ok || !worker.online {
        return false;
    }
    if worker.max_slots > 0 && worker.active_slots >= worker.max_slots {
        return false;
    }
    if req.is_image {
        if worker.host_any_busy {
            return false;
        }
    } else if worker.host_image_busy || worker.host_voice_yield {
        return false;
    }
    if req.metered {
        if req.single {
            if req.any_active {
                return false;
            }
        } else if req.reserved_w + i64::from(worker.additional_w) > req.available_w {
            return false;
        }
    }
    true
}

/// Explain why an ineligible worker could not take the request.
pub fn rejection_reason(req: &DispatchRequest, worker: &Worker) -> &'static str {
    if !worker.capability_ok {
        return "capability";
    }
    if !worker.online {
        return "circuit";
    }
    if req.is_image {
        if worker.host_any_busy {
            return "busy";
        }
    } else if worker.host_image_busy || worker.host_voice_yield {
        return "busy";
    }
    if worker.max_slots > 0 && worker.active_slots >= worker.max_slots {
        return "busy";
    }
    if req.metered {
        if req.single {
            if req.any_active {
                return "power";
            }
        } else if req.reserved_w + i64::from(worker.additional_w) > req.available_w {
            return "power";
        }
    }
    ""
}

/// Total-order heuristic cost tuple — lower is better.
pub fn score(req: &DispatchRequest, worker: &Worker) -> [i64; 8] {
    let load_pct = if worker.max_slots == 0 {
        0
    } else {
        (i64::from(worker.active_slots) * 1000) / i64::from(worker.max_slots)
    };
    let cold_flag = if worker.on_demand && !worker.backend_running
        && worker.active_slots == 0
    {
        1
    } else {
        0
    };
    let sibling_busy = if worker.on_demand && worker.active_slots == 0 && worker.host_any_busy {
        2
    } else {
        0
    };
    let host_rank = sibling_busy + cold_flag;
    if req.ordered {
        return [
            host_rank,
            load_pct,
            i64::from(worker.quality_rank),
            i64::from(worker.latency_bucket),
            0,
            0,
            0,
            i64::from(worker.id),
        ];
    }
    let wake_flag = if worker.active_slots > 0 || worker.backend_running { 0 } else { 1 };
    [
        host_rank,
        load_pct,
        i64::from(worker.latency_bucket),
        wake_flag,
        i64::from(worker.additional_w),
        i64::from(worker.draw_w),
        i64::from(worker.quality_rank),
        i64::from(worker.id),
    ]
}

/// Choose the globally optimal eligible worker index, or `None`.
pub fn select(req: &DispatchRequest, workers: &[Worker]) -> Option<usize> {
    let mut best: Option<usize> = None;
    let mut best_key: Option<[i64; 8]> = None;
    for (index, worker) in workers.iter().enumerate() {
        if !eligible(req, worker) {
            continue;
        }
        let key = score(req, worker);
        if best.is_none() || best_key.is_some_and(|current| key < current) {
            best = Some(index);
            best_key = Some(key);
        }
    }
    best
}

/// Available parallel slots contributed by one dynamic fleet worker.
pub fn worker_free_slots(worker: &Worker, include_on_demand: bool) -> i32 {
    if !worker.capability_ok || !worker.online {
        return 0;
    }
    if worker.host_image_busy || worker.host_voice_yield {
        return 0;
    }
    if worker.on_demand && !include_on_demand {
        return 0;
    }
    if worker.max_slots == 0 {
        return 1;
    }
    (worker.max_slots - worker.active_slots).max(0)
}

/// Compute bounded dynamic swarm concurrency from the live worker pool.
pub fn auto_concurrency(workers: &[Worker], max_cap: i32, include_on_demand: bool) -> i32 {
    if max_cap <= 0 {
        return 0;
    }
    let total: i32 = workers
        .iter()
        .map(|worker| worker_free_slots(worker, include_on_demand))
        .sum();
    max_cap.min(1.max(total))
}

/// Convert non-negative watts to exact quarter-watt integers for Lean parity.
pub fn quarter_watts(watts: Option<f64>) -> i32 {
    match watts {
        Some(value) if value > 0.0 => (value * 4.0).round_ties_even() as i32,
        _ => 0,
    }
}

/// Map an observed EWMA latency (ms) to a coarse heuristic bucket.
pub fn latency_bucket_from_ms(latency_ms: Option<f64>) -> i32 {
    match latency_ms {
        None => 0,
        Some(value) if value <= 0.0 => 0,
        Some(value) if value < 500.0 => 0,
        Some(value) if value < 2000.0 => 1,
        Some(value) if value < 5000.0 => 2,
        Some(value) if value < 12000.0 => 3,
        Some(_) => 4,
    }
}

/// Thread-safe EWMA latency tracker with decay so recovered nodes rejoin.
pub struct LatencyTracker {
    alpha: f64,
    decay_after_s: f64,
    samples: Mutex<HashMap<String, (f64, f64)>>,
}

impl Default for LatencyTracker {
    fn default() -> Self {
        Self::new(0.35, 300.0)
    }
}

impl LatencyTracker {
    pub fn new(alpha: f64, decay_after_s: f64) -> Self {
        LatencyTracker {
            alpha,
            decay_after_s,
            samples: Mutex::new(HashMap::new()),
        }
    }

    pub fn record(&self, channel_name: &str, elapsed_s: f64, now: Option<f64>) {
        if elapsed_s < 0.0 {
            return;
        }
        let ts = now.unwrap_or_else(crate::sampler::mono_now);
        let ms = elapsed_s * 1000.0;
        let mut samples = self.samples.lock().unwrap();
        let ewma = match samples.get(channel_name) {
            Some((previous, stamp)) if ts - stamp <= self.decay_after_s => {
                self.alpha * ms + (1.0 - self.alpha) * previous
            }
            _ => ms,
        };
        samples.insert(channel_name.to_string(), (ewma, ts));
    }

    pub fn latency_ms(&self, channel_name: &str, now: Option<f64>) -> Option<f64> {
        let ts = now.unwrap_or_else(crate::sampler::mono_now);
        let samples = self.samples.lock().unwrap();
        let (value, stamp) = samples.get(channel_name)?;
        if ts - stamp > self.decay_after_s {
            return None;
        }
        Some(format!("{value:.1}").parse().unwrap_or(*value))
    }

    pub fn bucket(&self, channel_name: &str, now: Option<f64>) -> i32 {
        latency_bucket_from_ms(self.latency_ms(channel_name, now))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_eligible_basic() {
        let req = DispatchRequest::default();
        let w = Worker::default();
        assert!(eligible(&req, &w));
    }

    #[test]
    fn test_eligible_offline() {
        let req = DispatchRequest::default();
        let w = Worker {
            online: false,
            ..Default::default()
        };
        assert!(!eligible(&req, &w));
    }

    #[test]
    fn test_eligible_slots_full() {
        let req = DispatchRequest::default();
        let w = Worker {
            active_slots: 1,
            max_slots: 1,
            ..Default::default()
        };
        assert!(!eligible(&req, &w));
    }

    #[test]
    fn test_eligible_image_and_voice_yield() {
        let req = DispatchRequest::default();
        let busy_image = Worker {
            host_image_busy: true,
            ..Default::default()
        };
        assert!(!eligible(&req, &busy_image));
        let voice_yield = Worker {
            host_voice_yield: true,
            ..Default::default()
        };
        assert!(!eligible(&req, &voice_yield));
        // Image renders only yield to any active backend on the same host.
        let image_req = DispatchRequest {
            is_image: true,
            ..Default::default()
        };
        assert!(eligible(&image_req, &busy_image));
        let any_busy = Worker {
            host_any_busy: true,
            ..Default::default()
        };
        assert!(!eligible(&image_req, &any_busy));
    }

    #[test]
    fn test_eligible_metered_single_and_budget() {
        let req = DispatchRequest {
            metered: true,
            available_w: 100,
            reserved_w: 20,
            ..Default::default()
        };
        let fits = Worker {
            additional_w: 80,
            ..Default::default()
        };
        assert!(eligible(&req, &fits));
        let over = Worker {
            additional_w: 81,
            ..Default::default()
        };
        assert!(!eligible(&req, &over));
        assert_eq!(rejection_reason(&req, &over), "power");
        let single = DispatchRequest {
            metered: true,
            single: true,
            any_active: true,
            ..Default::default()
        };
        assert!(!eligible(&single, &fits));
        assert_eq!(rejection_reason(&single, &fits), "power");
    }

    #[test]
    fn test_select_picks_first_eligible() {
        let req = DispatchRequest::default();
        let workers = vec![Worker::default(), Worker::default()];
        assert_eq!(select(&req, &workers), Some(0));
    }

    #[test]
    fn test_select_none_when_all_ineligible() {
        let req = DispatchRequest::default();
        let workers = vec![Worker {
            online: false,
            ..Default::default()
        }];
        assert_eq!(select(&req, &workers), None);
    }

    #[test]
    fn test_select_prefers_resident_then_balanced_worker() {
        let req = DispatchRequest::default();
        let workers = vec![
            Worker {
                id: 1,
                on_demand: true,
                ..Default::default()
            },
            Worker {
                id: 2,
                active_slots: 1,
                max_slots: 2,
                quality_rank: 2,
                ..Default::default()
            },
            Worker {
                id: 3,
                active_slots: 0,
                max_slots: 2,
                quality_rank: 2,
                ..Default::default()
            },
        ];
        // Equal load percentage; latency/wake/draw/quality ranks break the tie.
        assert_eq!(select(&req, &workers), Some(2));
    }

    #[test]
    fn test_select_avoids_idle_sibling_on_busy_host() {
        let req = DispatchRequest {
            ordered: true,
            ..Default::default()
        };
        let workers = vec![
            Worker {
                id: 0,
                host_group: 0,
                on_demand: true,
                backend_running: true,
                active_slots: 0,
                max_slots: 2,
                host_any_busy: true,
                quality_rank: 0,
                ..Default::default()
            },
            Worker {
                id: 1,
                host_group: 1,
                on_demand: true,
                backend_running: false,
                active_slots: 0,
                max_slots: 2,
                host_any_busy: false,
                quality_rank: 1,
                ..Default::default()
            },
        ];
        // Even though worker 0 is warm and higher rank, worker 1 on a free host avoids thrashing.
        assert_eq!(select(&req, &workers), Some(1));
    }

    #[test]
    fn test_slots_and_auto_concurrency() {
        let workers = [
            Worker {
                max_slots: 2,
                active_slots: 1,
                ..Default::default()
            },
            Worker {
                max_slots: 2,
                active_slots: 0,
                on_demand: true,
                ..Default::default()
            },
        ];
        assert_eq!(worker_free_slots(&workers[0], true), 1);
        assert_eq!(worker_free_slots(&workers[1], false), 0);
        assert_eq!(worker_free_slots(&workers[1], true), 2);
        assert_eq!(auto_concurrency(&workers, 16, true), 3);
        assert_eq!(auto_concurrency(&workers, 16, false), 1);
        assert_eq!(auto_concurrency(&workers, 1, true), 1);
        assert_eq!(auto_concurrency(&workers, 0, true), 0);
    }

    #[test]
    fn test_quarter_watts_and_latency_buckets() {
        assert_eq!(quarter_watts(None), 0);
        assert_eq!(quarter_watts(Some(-1.0)), 0);
        assert_eq!(quarter_watts(Some(20.0)), 80);
        assert_eq!(quarter_watts(Some(0.1)), 0);
        assert_eq!(latency_bucket_from_ms(None), 0);
        assert_eq!(latency_bucket_from_ms(Some(499.9)), 0);
        assert_eq!(latency_bucket_from_ms(Some(500.0)), 1);
        assert_eq!(latency_bucket_from_ms(Some(12_000.0)), 4);
    }

    #[test]
    fn test_latency_tracker_ewma_decay_and_rounding() {
        let tracker = LatencyTracker::new(0.35, 300.0);
        tracker.record("ch", 1.0, Some(10.0));
        assert_eq!(tracker.latency_ms("ch", Some(10.0)), Some(1000.0));
        tracker.record("ch", 0.5, Some(20.0));
        // 0.35*500 + 0.65*1000 = 825.0
        assert_eq!(tracker.latency_ms("ch", Some(20.0)), Some(825.0));
        assert_eq!(tracker.bucket("ch", Some(20.0)), 1);
        assert_eq!(tracker.latency_ms("ch", Some(400.0)), None);
        tracker.record("ch", -1.0, Some(400.0));
        assert_eq!(tracker.latency_ms("ch", Some(400.0)), None);
    }
}
