//! Compare the Rust fleet scheduler with the production Python scheduler.
//! Covers eligibility, rejection reasons, ordering, slots, concurrency and
//! the latency tracker.

use fluxibri_gate::fleet::{
    auto_concurrency, eligible, latency_bucket_from_ms, quarter_watts, rejection_reason, score,
    select, worker_free_slots, DispatchRequest, LatencyTracker, Worker,
};
use serde_json::{json, Value};
use std::io::Write;
use std::process::{Command, Stdio};

fn python(script: &str, input: &Value) -> Value {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    let mut child = Command::new("python3")
        .current_dir(root)
        .arg("-c")
        .arg(script)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    child
        .stdin
        .take()
        .unwrap()
        .write_all(serde_json::to_string(input).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    serde_json::from_slice(&output.stdout).unwrap()
}

#[test]
fn scheduler_decisions_match_python() {
    let requests: Vec<Value> = vec![
        json!({"is_image": false, "metered": false}),
        json!({"is_image": true, "metered": false}),
        json!({"is_image": false, "metered": true, "available_w": 100, "reserved_w": 20}),
        json!({"is_image": false, "metered": true, "single": true, "any_active": true}),
        json!({"metered": true, "ordered": true, "available_w": 80, "reserved_w": 0}),
    ];
    let mut workers = Vec::new();
    let mut id = 0;
    for capability_ok in [true, false] {
        for online in [true, false] {
            for max_slots in [0, 1, 2] {
                for active_slots in [0, 1, 2] {
                    for flags in 0..8 {
                        let on_demand = id % 3 == 0;
                        workers.push(json!({
                            "id": id,
                            "host_group": id % 3,
                            "capability_ok": capability_ok,
                            "online": online,
                            "active_slots": active_slots,
                            "max_slots": max_slots,
                            "draw_w": 20 + (id % 4) * 5,
                            "additional_w": 10 + (id % 3) * 10,
                            "on_demand": on_demand,
                            "backend_running": !on_demand || (flags & 4 != 0),
                            "host_image_busy": flags & 1 != 0,
                            "host_voice_yield": flags & 2 != 0,
                            "host_any_busy": flags & 1 != 0,
                            "quality_rank": id % 4,
                            "latency_bucket": id % 5,
                        }));
                        id += 1;
                    }
                }
            }
        }
    }

    let script = r#"import json,sys
from powergate.fleet_scheduler import (
    Worker, DispatchRequest, eligible, rejection_reason, score, select_worker,
    worker_free_slots, auto_concurrency, quarter_watts, latency_bucket_from_ms,
    LatencyTracker,
)
data=json.load(sys.stdin)
out=[]
for raw_req in data["requests"]:
    req=DispatchRequest(**raw_req)
    ws=[Worker(**raw) for raw in data["workers"]]
    best=select_worker(req, ws)
    out.append({
      "eligible": [eligible(req, w) for w in ws],
      "reasons": [rejection_reason(req, w) for w in ws],
      "scores": [list(score(req, w)) for w in ws],
      "selected": None if best is None else best.id,
      "free_resident": [worker_free_slots(w, include_on_demand=False) for w in ws],
      "free_all": [worker_free_slots(w, include_on_demand=True) for w in ws],
      "auto_resident": auto_concurrency(ws, 16, include_on_demand=False),
      "auto_all": auto_concurrency(ws, 16, include_on_demand=True),
      "auto_cap_one": auto_concurrency(ws, 1, include_on_demand=True),
    })
tracker=LatencyTracker(alpha=0.35, decay_after_s=300.0)
tracker.record("a", 1.0, now=10.0)
tracker.record("a", 0.5, now=20.0)
tracker.record("b", 2.5, now=30.0)
tracker.record("a", 0.25, now=400.0)
out.append({
  "quarter": [quarter_watts(x) for x in [None, -1, 0, 20, 0.1, 15.125]],
  "buckets": [latency_bucket_from_ms(x) for x in [None, -5, 0, 499.9, 500, 1999.9, 2000, 4999, 5000, 11999, 12000]],
  "latency_a_20": tracker.latency_ms("a", now=20.0),
  "latency_a_400": tracker.latency_ms("a", now=400.0),
  "latency_b_400": tracker.latency_ms("b", now=400.0),
  "bucket_a_400": tracker.bucket("a", now=400.0),
  "latency_a_1000": tracker.latency_ms("a", now=1000.0),
})
print(json.dumps(out))
"#;
    let reference = python(script, &json!({"requests": requests, "workers": workers}));
    let rust_workers: Vec<Worker> = workers
        .iter()
        .map(|value| serde_json::from_value(value.clone()).unwrap())
        .collect();
    for (index, raw_req) in requests.iter().enumerate() {
        let req: DispatchRequest = serde_json::from_value(raw_req.clone()).unwrap();
        let selected = select(&req, &rust_workers).map(|i| rust_workers[i].id);
        let actual = json!({
            "eligible": rust_workers.iter().map(|w| eligible(&req, w)).collect::<Vec<_>>(),
            "reasons": rust_workers.iter().map(|w| rejection_reason(&req, w)).collect::<Vec<_>>(),
            "scores": rust_workers.iter().map(|w| score(&req, w).to_vec()).collect::<Vec<_>>(),
            "selected": selected,
            "free_resident": rust_workers.iter().map(|w| worker_free_slots(w, false)).collect::<Vec<_>>(),
            "free_all": rust_workers.iter().map(|w| worker_free_slots(w, true)).collect::<Vec<_>>(),
            "auto_resident": auto_concurrency(&rust_workers, 16, false),
            "auto_all": auto_concurrency(&rust_workers, 16, true),
            "auto_cap_one": auto_concurrency(&rust_workers, 1, true),
        });
        assert_eq!(actual, reference[index], "request {raw_req}");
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
    let actual = json!({
        "quarter": quarter,
        "buckets": buckets,
        "latency_a_20": tracker.latency_ms("a", Some(20.0)),
        "latency_a_400": tracker.latency_ms("a", Some(400.0)),
        "latency_b_400": tracker.latency_ms("b", Some(400.0)),
        "bucket_a_400": tracker.bucket("a", Some(400.0)),
        "latency_a_1000": tracker.latency_ms("a", Some(1000.0)),
    });
    assert_eq!(actual, reference[requests.len()]);
}
