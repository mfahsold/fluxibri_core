//! End-to-end binary CLI tests for `fluxibri-energy-exporter` (100% offline/sandboxed).

use serde_json::{json, Value};
use std::io::{self, Read, Write};
use std::net::TcpListener;
use std::process::Command;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;
use std::thread;
use std::time::{Duration, SystemTime, UNIX_EPOCH};

fn bin_path() -> &'static str {
    env!("CARGO_BIN_EXE_fluxibri-energy-exporter")
}

#[test]
fn cli_binary_help_and_configuration_errors() {
    let help = Command::new(bin_path()).arg("--help").output().unwrap();
    assert!(help.status.success());
    let stdout = String::from_utf8_lossy(&help.stdout);
    assert!(stdout.contains("ENERGY_STALE_MAX=900"));
    assert!(stdout.contains("--smard-renewable-url"));
    assert!(stdout.contains("--evcc-url"));

    // No sources -> exit 2.
    let no_src = Command::new(bin_path()).arg("--once").output().unwrap();
    assert_eq!(no_src.status.code(), Some(2));
    assert!(String::from_utf8_lossy(&no_src.stderr).contains("configuration error:"));

    // Non-loopback host rejected by default -> exit 2.
    let ext = Command::new(bin_path())
        .args(["--host", "0.0.0.0", "--energy-charts-country", "de", "--once"])
        .output()
        .unwrap();
    assert_eq!(ext.status.code(), Some(2));
    assert!(String::from_utf8_lossy(&ext.stderr).contains("not loopback"));

    // Unpaired SMARD renewable URL -> exit 2.
    let smard_half = Command::new(bin_path())
        .args(["--smard-url", "http://127.0.0.1:9999/ren", "--once"])
        .output()
        .unwrap();
    assert_eq!(smard_half.status.code(), Some(2));
}

#[test]
fn cli_binary_once_mode_redacts_secrets_and_serves_stub_if_loopback_allowed() {
    // Unreachable port with embedded credentials/query -> exit 1, zero secret leak.
    let fail = Command::new(bin_path())
        .args([
            "--energy-charts-url",
            "http://user:supersecret@127.0.0.1:1/signal?token=leakme",
            "--timeout",
            "0.2",
            "--once",
        ])
        .output()
        .unwrap();
    assert_eq!(fail.status.code(), Some(1));
    let stderr = String::from_utf8_lossy(&fail.stderr);
    let stdout = String::from_utf8_lossy(&fail.stdout);
    assert!(!stderr.contains("supersecret"));
    assert!(!stderr.contains("leakme"));
    assert!(!stdout.contains("supersecret"));
    let err_json: Value = serde_json::from_str(stderr.trim()).unwrap();
    assert_eq!(err_json["error"], "stale_upstream");

    // Ephemeral loopback TCP end-to-end test (cleanly skipped only if OS sandbox blocks bind/connect).
    let listener = match TcpListener::bind("127.0.0.1:0") {
        Ok(l) => l,
        Err(e) if e.kind() == io::ErrorKind::PermissionDenied => return,
        Err(e) => panic!("unexpected bind error: {e}"),
    };
    let port = listener.local_addr().unwrap().port();
    let _ = listener.set_nonblocking(true);

    let now_s = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs() as i64;
    let stop = Arc::new(AtomicBool::new(false));
    let stop_srv = stop.clone();
    let fail_evcc = Arc::new(AtomicBool::new(false));
    let fail_evcc_srv = fail_evcc.clone();

    let server = thread::spawn(move || {
        while !stop_srv.load(Ordering::Relaxed) {
            match listener.accept() {
                Ok((mut stream, _)) => {
                    let _ = stream.set_nonblocking(false);
                    let _ = stream.set_read_timeout(Some(Duration::from_secs(2)));
                    let mut req = [0u8; 4096];
                    let n = stream.read(&mut req).unwrap_or(0);
                    let req_str = String::from_utf8_lossy(&req[..n]);
                    let path = req_str
                        .lines()
                        .next()
                        .and_then(|l| l.split_whitespace().nth(1))
                        .unwrap_or("/");
                    let (status, body) = match path {
                        "/smard-ren" => (
                            200,
                            json!({"series": [[(now_s - 300) * 1000, 3600.0], [now_s * 1000, null]]})
                                .to_string(),
                        ),
                        "/smard-total" => (
                            200,
                            json!({"series": [[(now_s - 300) * 1000, 4000.0], [now_s * 1000, null]]})
                                .to_string(),
                        ),
                        "/smard-price" => (
                            200,
                            json!({"series": [[(now_s - 300) * 1000, -10.0], [now_s * 1000, null]]})
                                .to_string(),
                        ),
                        "/evcc" => {
                            if fail_evcc_srv.load(Ordering::SeqCst) {
                                (200, "{malformed".to_string())
                            } else {
                                (
                                    200,
                                    json!({
                                        "pvPower": 450.0,
                                        "homePower": 140.0,
                                        "batterySoc": 65.0,
                                        "batteryPower": -90.0,
                                        "tariffCo2": 110.0
                                    })
                                    .to_string(),
                                )
                            }
                        }
                        _ => (404, "{}".to_string()),
                    };
                    let resp = format!(
                        "HTTP/1.1 {status} OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
                        body.len()
                    );
                    let _ = stream.write_all(resp.as_bytes());
                }
                Err(e) if e.kind() == io::ErrorKind::WouldBlock => {
                    thread::sleep(Duration::from_millis(10));
                }
                Err(_) => break,
            }
        }
    });

    // Check if loopback TCP connect is permitted in this sandbox before asserting.
    if let Err(e) = std::net::TcpStream::connect_timeout(
        &format!("127.0.0.1:{port}").parse().unwrap(),
        Duration::from_secs(1),
    ) {
        stop.store(true, Ordering::SeqCst);
        let _ = server.join();
        if e.kind() == io::ErrorKind::PermissionDenied {
            return;
        }
        panic!("unexpected loopback connect error: {e}");
    }

    let ok_out = Command::new(bin_path())
        .args([
            "--evcc-url",
            &format!("http://127.0.0.1:{port}/evcc"),
            "--smard-url",
            &format!("http://127.0.0.1:{port}/smard-ren"),
            "--smard-total-url",
            &format!("http://127.0.0.1:{port}/smard-total"),
            "--smard-price-url",
            &format!("http://127.0.0.1:{port}/smard-price"),
            "--timeout",
            "2",
            "--once",
        ])
        .output()
        .unwrap();
    assert!(
        ok_out.status.success(),
        "stderr={}",
        String::from_utf8_lossy(&ok_out.stderr)
    );
    let snap: Value = serde_json::from_slice(&ok_out.stdout).unwrap();
    assert_eq!(snap["pv_w"], 450.0);
    assert_eq!(snap["load_w"], 140.0);
    assert_eq!(snap["battery_soc"], 65.0);
    assert_eq!(snap["battery_charge_w"], 90.0);
    assert_eq!(snap["grid_co2_g_kwh"], 110.0);
    assert_eq!(snap["grid_renewable_pct"], 90.0);
    assert_eq!(snap["surplus_price_eur_kwh"], -0.01);

    // Partial failure (corrupt evcc while SMARD healthy) must fail closed with exit 1!
    fail_evcc.store(true, Ordering::SeqCst);
    let fail_out = Command::new(bin_path())
        .args([
            "--evcc-url",
            &format!("http://127.0.0.1:{port}/evcc"),
            "--smard-url",
            &format!("http://127.0.0.1:{port}/smard-ren"),
            "--smard-total-url",
            &format!("http://127.0.0.1:{port}/smard-total"),
            "--timeout",
            "2",
            "--once",
        ])
        .output()
        .unwrap();
    assert_eq!(fail_out.status.code(), Some(1));
    assert!(fail_out.stdout.is_empty());

    stop.store(true, Ordering::SeqCst);
    let _ = server.join();
}
