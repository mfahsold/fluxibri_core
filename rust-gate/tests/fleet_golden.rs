//! Golden contract tests for the Rust fleet scheduler covering eligibility,
//! rejection reasons, ordering, slots, concurrency, and the latency tracker.

use fluxibri_gate::fleet::{
    auto_concurrency, eligible, latency_bucket_from_ms, quarter_watts, rejection_reason, score,
    select, worker_free_slots, DispatchRequest, LatencyTracker, Worker,
};
use fluxibri_gate::network::sha256_hex;
use serde_json::{json, Value};

#[test]
fn scheduler_decisions_golden_contract() {
    let requests: Vec<(Value, Option<i32>, usize, &str)> = vec![
        (
            json!({"is_image": false, "metered": false}),
            Some(20),
            12,
            "9bf42cd64b0a0091683327acc3c1025bda0e7d6f1424e85112487d58f58a164c",
        ),
        (
            json!({"is_image": true, "metered": false}),
            Some(30),
            24,
            "7ccbea7428007a32b6437a56ee60e80042417d538891fe11105dcca66df7b6c9",
        ),
        (
            json!({"is_image": false, "metered": true, "available_w": 100, "reserved_w": 20}),
            Some(20),
            12,
            "9bf42cd64b0a0091683327acc3c1025bda0e7d6f1424e85112487d58f58a164c",
        ),
        (
            json!({"is_image": false, "metered": true, "single": true, "any_active": true}),
            None,
            0,
            "8a1b94ddeed705381d6ceb8e340758f8ecba0169de2002f0b475ff21e8f8774c",
        ),
        (
            json!({"metered": true, "ordered": true, "available_w": 80, "reserved_w": 0}),
            Some(20),
            12,
            "df7c66562a410c9ccfaf6276060160fb38d3b464fb09d607435f96bae76846d1",
        ),
    ];

    let mut workers = Vec::new();
    let mut id = 0;
    for capability_ok in [true, false] {
        for online in [true, false] {
            for max_slots in [0, 1, 2] {
                for active_slots in [0, 1, 2] {
                    for flags in 0..8 {
                        let on_demand = id % 3 == 0;
                        workers.push(Worker {
                            id,
                            host_group: id % 3,
                            capability_ok,
                            online,
                            active_slots,
                            max_slots,
                            draw_w: 20 + (id % 4) * 5,
                            additional_w: 10 + (id % 3) * 10,
                            on_demand,
                            backend_running: !on_demand || (flags & 4 != 0),
                            host_image_busy: flags & 1 != 0,
                            host_voice_yield: flags & 2 != 0,
                            host_any_busy: flags & 1 != 0,
                            quality_rank: id % 4,
                            latency_bucket: id % 5,
                        });
                        id += 1;
                    }
                }
            }
        }
    }
    assert_eq!(workers.len(), 288);

    for (raw_req, expected_selected, expected_eligible_count, expected_sha256) in &requests {
        let req: DispatchRequest = serde_json::from_value(raw_req.clone()).unwrap();
        let elig: Vec<bool> = workers.iter().map(|w| eligible(&req, w)).collect();
        let reasons: Vec<&str> = workers.iter().map(|w| rejection_reason(&req, w)).collect();
        let scores: Vec<Vec<i64>> = workers.iter().map(|w| score(&req, w).to_vec()).collect();
        let selected = select(&req, &workers).map(|i| workers[i].id);
        let auto_resident = auto_concurrency(&workers, 16, false);
        let auto_all = auto_concurrency(&workers, 16, true);
        let auto_cap_one = auto_concurrency(&workers, 1, true);

        // Invariant checks on every single worker in the 288-worker grid.
        for ((w, &is_elig), &reason) in workers.iter().zip(&elig).zip(&reasons) {
            assert_eq!(is_elig, reason.is_empty(), "eligibility/reason mismatch for worker {}", w.id);
        }
        assert_eq!(selected, *expected_selected, "selected mismatch for {raw_req}");
        assert_eq!(
            elig.iter().filter(|&&x| x).count(),
            *expected_eligible_count,
            "eligible count mismatch for {raw_req}"
        );
        assert_eq!(auto_resident, 8);
        assert_eq!(auto_all, 14);
        assert_eq!(auto_cap_one, 1);

        let canonical = json!({
            "eligible": elig,
            "reasons": reasons,
            "scores": scores,
            "selected": selected,
            "free_resident": workers.iter().map(|w| worker_free_slots(w, false)).collect::<Vec<_>>(),
            "free_all": workers.iter().map(|w| worker_free_slots(w, true)).collect::<Vec<_>>(),
            "auto_resident": auto_resident,
            "auto_all": auto_all,
            "auto_cap_one": auto_cap_one,
        });
        let digest = sha256_hex(serde_json::to_string(&canonical).unwrap().as_bytes());
        assert_eq!(digest, *expected_sha256, "golden digest mismatch for {raw_req}");
    }

    let tracker = LatencyTracker::new(0.35, 300.0);
    tracker.record("a", 1.0, Some(10.0));
    tracker.record("a", 0.5, Some(20.0));
    tracker.record("b", 2.5, Some(30.0));
    tracker.record("a", 0.25, Some(400.0));
    let quarter: Vec<i32> = [
        None,
        Some(-1.0),
        Some(0.0),
        Some(20.0),
        Some(0.1),
        Some(15.125),
    ]
    .iter()
    .map(|value| quarter_watts(*value))
    .collect();
    let buckets: Vec<i32> = [
        None,
        Some(-5.0),
        Some(0.0),
        Some(499.9),
        Some(500.0),
        Some(1999.9),
        Some(2000.0),
        Some(4999.0),
        Some(5000.0),
        Some(11999.0),
        Some(12000.0),
    ]
    .iter()
    .map(|value| latency_bucket_from_ms(*value))
    .collect();
    assert_eq!(quarter, vec![0, 0, 0, 80, 0, 60]);
    assert_eq!(buckets, vec![0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4]);
    assert_eq!(tracker.latency_ms("a", Some(20.0)), Some(250.0));
    assert_eq!(tracker.latency_ms("a", Some(400.0)), Some(250.0));
    assert_eq!(tracker.latency_ms("b", Some(400.0)), None);
    assert_eq!(tracker.bucket("a", Some(400.0)), 0);
    assert_eq!(tracker.latency_ms("a", Some(1000.0)), None);
}
