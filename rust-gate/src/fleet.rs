//! Fleet scheduler — port of powergate/fleet_scheduler.py
//!
//! Pure decision logic, no I/O. Bit-for-bit aligned with the Lean 4
//! verification in verification/FleetDispatch.lean.

#[derive(Clone, Debug)]
pub struct Worker {
    pub id: i32,
    pub host_group: i32,
    pub capability_ok: bool,
    pub online: bool,
    pub active_slots: i32,
    pub max_slots: i32,
    pub draw_w: i32,
    pub additional_w: i32,
    pub on_demand: bool,
    pub host_image_busy: bool,
    pub host_voice_yield: bool,
    pub host_any_busy: bool,
    pub quality_rank: i32,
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
            host_image_busy: false,
            host_voice_yield: false,
            host_any_busy: false,
            quality_rank: 0,
            latency_bucket: 0,
        }
    }
}

#[derive(Clone, Debug)]
pub struct DispatchRequest {
    pub is_image: bool,
    pub metered: bool,
    pub single: bool,
    pub available_w: i32,
    pub reserved_w: i32,
    pub any_active: bool,
    pub ordered: bool,
}

impl Default for DispatchRequest {
    fn default() -> Self {
        DispatchRequest {
            is_image: false,
            metered: false,
            single: false,
            available_w: 0,
            reserved_w: 0,
            any_active: false,
            ordered: false,
        }
    }
}

pub fn eligible(req: &DispatchRequest, w: &Worker) -> bool {
    if !w.capability_ok || !w.online {
        return false;
    }
    if w.max_slots > 0 && w.active_slots >= w.max_slots {
        return false;
    }
    if req.is_image {
        if w.host_any_busy {
            return false;
        }
    }
    if w.host_voice_yield {
        return false;
    }
    if req.metered {
        let total = req.reserved_w + w.additional_w;
        if total > req.available_w {
            return false;
        }
    }
    true
}

pub fn select(req: &DispatchRequest, workers: &[Worker]) -> Option<usize> {
    let mut best: Option<usize> = None;
    let mut best_score = i64::MIN;

    for (i, w) in workers.iter().enumerate() {
        if !eligible(req, w) {
            continue;
        }
        // Score: lower is better for dynamic (balance), higher for ordered (quality)
        let score = if req.ordered {
            // Ordered: prefer quality_rank, then latency, then draw
            -(w.quality_rank as i64) * 1000 - (w.latency_bucket as i64) * 100 - (w.draw_w as i64)
        } else {
            // Dynamic: prefer less loaded, then lower draw, then latency
            let load = w.active_slots as i64;
            let draw = w.draw_w as i64;
            let latency = w.latency_bucket as i64;
            -(load * 1000 + draw * 10 + latency)
        };

        if score > best_score {
            best_score = score;
            best = Some(i);
        }
    }
    best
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
}
