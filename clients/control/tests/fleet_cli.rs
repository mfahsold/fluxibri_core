use serde_json::{Value, json};
use std::io::{BufRead, BufReader, Write};
use std::os::unix::net::UnixListener;
use std::path::{Path, PathBuf};
use std::process::Command;
use std::thread;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

struct SocketPath(PathBuf);

impl SocketPath {
    fn new() -> Self {
        let nonce = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .unwrap()
            .as_nanos();
        let default_tmp = std::env::temp_dir();
        let base = if default_tmp.as_os_str().len() > 48 && Path::new("/tmp").is_dir() {
            PathBuf::from("/tmp")
        } else {
            default_tmp
        };
        Self(base.join(format!(
            "flx-fleet-{}-{}.sock",
            std::process::id(),
            nonce % 1_000_000_000
        )))
    }
}

impl Drop for SocketPath {
    fn drop(&mut self) {
        let _ = std::fs::remove_file(&self.0);
    }
}

#[test]
fn fleet_command_preserves_unknown_and_propagates_service_errors() {
    for (reply, success) in [
        (
            json!({"id": 1, "ok": true, "result": {"channels": [{"name": "worker", "on_demand": true, "ok": null}]}}),
            true,
        ),
        (
            json!({"id": 1, "ok": false, "error": {"code": "method_not_found", "message": "Fleet method unavailable"}}),
            false,
        ),
    ] {
        let socket = SocketPath::new();
        let listener = UnixListener::bind(&socket.0).unwrap();
        listener.set_nonblocking(true).unwrap();
        let server = thread::spawn(move || {
            let deadline = Instant::now() + Duration::from_secs(5);
            let (mut stream, _) = loop {
                match listener.accept() {
                    Ok(connection) => break connection,
                    Err(error) if error.kind() == std::io::ErrorKind::WouldBlock => {
                        assert!(Instant::now() < deadline, "client did not connect");
                        thread::sleep(Duration::from_millis(10));
                    }
                    Err(error) => panic!("listener failed: {error}"),
                }
            };
            let mut line = String::new();
            BufReader::new(&stream).read_line(&mut line).unwrap();
            let request: Value = serde_json::from_str(&line).unwrap();
            assert_eq!(request["method"], "workspace.fleet");
            writeln!(stream, "{reply}").unwrap();
        });
        let output = Command::new(env!("CARGO_BIN_EXE_fluxibri-control"))
            .arg("fleet")
            .arg(&socket.0)
            .output()
            .unwrap();
        server.join().unwrap();
        assert_eq!(output.status.success(), success);
        if success {
            let result: Value = serde_json::from_slice(&output.stdout).unwrap();
            assert!(result["channels"][0]["ok"].is_null());
        } else {
            assert!(String::from_utf8_lossy(&output.stderr).contains("Fleet method unavailable"));
            assert!(output.stdout.is_empty());
        }
    }
}
