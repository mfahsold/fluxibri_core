//! CLI argument parsing, isolation validation, config check (`--check`),
//! and Lean 4 parity evaluators (`--eval-policy`, `--eval-fleet`).

use fluxibri_gate::config::{self, GateConfig};
use fluxibri_gate::fleet::{auto_concurrency, select as select_worker, DispatchRequest, Worker};
use fluxibri_gate::policy::{surplus_w, Decision, Models, Policy, Signals};
use fluxibri_gate::telemetry;
use serde_json::{json, Value};

#[derive(Debug, Default)]
pub(crate) struct Args {
    pub(crate) experimental: bool,
    pub(crate) production: bool,
    pub(crate) check: bool,
    pub(crate) eval_policy: bool,
    pub(crate) eval_fleet: bool,
    pub(crate) env_path: Option<String>,
    pub(crate) network_path: Option<String>,
    pub(crate) env_only: bool,
    pub(crate) json: bool,
    pub(crate) port: Option<u16>,
    pub(crate) bind: Option<String>,
}

pub(crate) fn invalid(message: impl Into<String>) -> std::io::Error {
    std::io::Error::new(std::io::ErrorKind::InvalidInput, message.into())
}

pub(crate) fn parse_args(args: impl IntoIterator<Item = String>) -> std::io::Result<Args> {
    let mut result = Args::default();
    let mut args = args.into_iter();
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--experimental" => result.experimental = true,
            "--production" => result.production = true,
            "--check" => result.check = true,
            "--eval-policy" => result.eval_policy = true,
            "--eval-fleet" => result.eval_fleet = true,
            "--env-only" => result.env_only = true,
            "--json" => result.json = true,
            "--env" | "--env-file" => {
                result.env_path = Some(
                    args.next()
                        .filter(|v| !v.starts_with("--") && !v.is_empty())
                        .ok_or_else(|| invalid("--env requires a path"))?,
                )
            }
            "--network" => {
                result.network_path = Some(
                    args.next()
                        .filter(|v| !v.starts_with("--") && !v.is_empty())
                        .ok_or_else(|| invalid("--network requires a path"))?,
                )
            }
            "--bind" => {
                result.bind = Some(
                    args.next()
                        .filter(|v| !v.starts_with("--") && !v.trim().is_empty())
                        .ok_or_else(|| invalid("--bind requires an address"))?,
                )
            }
            "--port" => {
                let value = args
                    .next()
                    .ok_or_else(|| invalid("--port requires a port"))?;
                result.port = Some(
                    value
                        .parse::<u16>()
                        .ok()
                        .filter(|v| *v != 0)
                        .ok_or_else(|| invalid("invalid --port"))?,
                );
            }
            _ => return Err(invalid("unknown argument")),
        }
    }
    let modes = [
        result.experimental,
        result.production,
        result.check,
        result.eval_policy,
        result.eval_fleet,
    ]
    .into_iter()
    .filter(|flag| *flag)
    .count();
    if modes != 1 {
        return Err(invalid(
            "pass exactly one mode: --production, --experimental, --check, --eval-policy, or --eval-fleet",
        ));
    }
    if (result.json || result.env_only) && !result.check {
        return Err(invalid("--json and --env-only require --check"));
    }
    if (result.bind.is_some() || result.port.is_some())
        && !(result.production || result.experimental)
    {
        return Err(invalid(
            "--bind and --port require --production or --experimental",
        ));
    }
    if (result.env_path.is_some() || result.network_path.is_some())
        && (result.eval_policy || result.eval_fleet)
    {
        return Err(invalid(
            "--env and --network cannot be used with --eval-policy or --eval-fleet",
        ));
    }
    Ok(result)
}

pub(crate) fn validate_isolation(config: &GateConfig, production: bool) -> std::io::Result<()> {
    if !production && config.port == 8091 {
        return Err(invalid(
            "experimental mode cannot use the production port 8091",
        ));
    }
    if !config::is_loopback_bind(&config.bind) {
        return Err(invalid("Rust gate requires a loopback --bind address"));
    }
    Ok(())
}

pub(crate) type LoadedConfigPairs = (Vec<(String, String)>, Option<std::path::PathBuf>);

pub(crate) fn load_config_pairs(
    args: &Args,
    stdin_text: Option<&str>,
) -> Result<LoadedConfigPairs, String> {
    let mut pairs = if let Some(path) = &args.env_path {
        if path == "-" {
            let text = match stdin_text {
                Some(t) => t.to_string(),
                None => {
                    use std::io::Read;
                    let mut buf = String::new();
                    std::io::stdin()
                        .read_to_string(&mut buf)
                        .map_err(|e| format!("cannot read stdin env: {e}"))?;
                    buf
                }
            };
            config::parse_env_text(&text)
                .map_err(|e| format!("cannot parse env from stdin: {e}"))?
        } else {
            config::load_env_file(path).map_err(|e| format!("cannot read --env file: {e}"))?
        }
    } else {
        Vec::new()
    };
    if !args.env_only {
        pairs.extend(config::env_pairs()?);
    }
    let env_file_path = args
        .env_path
        .as_deref()
        .filter(|path| *path != "-")
        .map(std::path::PathBuf::from);
    Ok((pairs, env_file_path))
}

pub(crate) fn run_check(args: &Args, stdin_text: Option<&str>) -> (i32, String, String) {
    let loaded = load_config_pairs(args, stdin_text).and_then(|(pairs, env_file_path)| {
        let network_override = args.network_path.as_deref().map(std::path::Path::new);
        config::config_from_pairs_with_options(&pairs, env_file_path.as_deref(), network_override)
    });
    match loaded {
        Ok(cfg) => {
            if args.json {
                let out = serde_json::to_string(&cfg.to_check_json()).unwrap_or_default();
                (0, format!("{out}\n"), String::new())
            } else {
                (0, format!("{}\n", cfg.describe()), String::new())
            }
        }
        Err(problem) => {
            if args.json {
                let out = serde_json::to_string(&json!({
                    "ok": false,
                    "problems": [problem],
                }))
                .unwrap_or_default();
                (1, format!("{out}\n"), String::new())
            } else {
                (
                    1,
                    String::new(),
                    format!("powergate config error: {problem}\n"),
                )
            }
        }
    }
}

fn decision_rank(decision: &Decision, policy: &Policy) -> i32 {
    if !decision.allowed {
        return 0;
    }
    if decision.tier == "small" && decision.max_tokens == policy.small_max_tokens {
        return 1;
    }
    if decision.tier == "large" && decision.max_tokens == policy.large_max_tokens {
        return 2;
    }
    if decision.tier == "large" && decision.max_tokens == policy.batch_max_tokens {
        return 3;
    }
    -1
}

fn eval_policy_row(row: &Value) -> Value {
    let Some(obj) = row.as_object() else {
        return json!({"ok": false, "problems": ["input row must be a JSON object"], "warnings": []});
    };
    let policy: Policy = if let Some(raw_json) = obj.get("policy_json").and_then(Value::as_str) {
        if raw_json.trim().is_empty() {
            Policy::default()
        } else {
            match serde_json::from_str::<Policy>(raw_json) {
                Ok(p) => p,
                Err(err) => {
                    return json!({"ok": false, "problems": [format!("invalid policy_json: {err}")], "warnings": []});
                }
            }
        }
    } else if let Some(policy_val) = obj.get("policy") {
        if policy_val.is_null() {
            Policy::default()
        } else {
            match serde_json::from_value::<Policy>(policy_val.clone()) {
                Ok(p) => p,
                Err(err) => {
                    return json!({"ok": false, "problems": [format!("invalid policy: {err}")], "warnings": []});
                }
            }
        }
    } else {
        Policy::default()
    };
    let policy_problems = policy.validate();
    if !policy_problems.is_empty() {
        return json!({"ok": false, "problems": policy_problems, "warnings": []});
    }

    let models: Models = if let Some(models_val) = obj.get("models") {
        if models_val.is_null() {
            Models::default()
        } else {
            match serde_json::from_value::<Models>(models_val.clone()) {
                Ok(m) => m,
                Err(err) => {
                    return json!({"ok": false, "problems": [format!("invalid models: {err}")], "warnings": []});
                }
            }
        }
    } else {
        Models::default()
    };

    let stale = obj.get("stale").and_then(Value::as_bool).unwrap_or(false);
    let job_class = obj
        .get("job_class")
        .and_then(Value::as_str)
        .unwrap_or("interactive");
    let mut problems: Vec<String> = Vec::new();
    let mut warnings: Vec<String> = Vec::new();
    let mut sample_ts: Option<f64> = None;

    let signals: Signals = if let Some(payload) = obj.get("payload") {
        let decoded = match telemetry::signals_from(payload) {
            Ok(s) => s,
            Err(err) => {
                return json!({"ok": false, "problems": [err], "warnings": warnings});
            }
        };
        sample_ts = match telemetry::sample_timestamp(payload) {
            Ok(ts) => ts,
            Err(err) => {
                return json!({"ok": false, "problems": [err], "warnings": warnings});
            }
        };
        if let Some(map) = payload.as_object() {
            let mut keys: Vec<&String> = map.keys().collect();
            keys.sort();
            let mut unused = Vec::new();
            for key in keys {
                if telemetry::is_measurement_key(key) && map[key].is_string() {
                    warnings.push(format!("{key} is a string; send a JSON number"));
                }
                if !telemetry::is_known_key(key) {
                    unused.push(key.as_str());
                }
            }
            if !unused.is_empty() {
                warnings.push(format!("unused keys: {}", unused.join(", ")));
            }
        }
        if let (Some(stamp), Some(now_s)) = (sample_ts, obj.get("now_s").and_then(Value::as_f64)) {
            let age = now_s - stamp;
            if let Some(max_age) = obj.get("max_age_s").and_then(Value::as_f64) {
                if age > max_age {
                    problems.push(format!(
                        "snapshot is {age:.0}s old; ENERGY_STALE_MAX is {max_age}s"
                    ));
                }
            }
            if let Some(skew) = obj.get("clock_skew_s").and_then(Value::as_f64) {
                if age < -skew {
                    problems.push(format!(
                        "snapshot is dated {:.0}s in the future; ENERGY_TTL is {skew}s",
                        -age
                    ));
                }
            }
        }
        decoded
    } else if let Some(sig_val) = obj.get("signals") {
        match serde_json::from_value::<Signals>(sig_val.clone()) {
            Ok(s) => s,
            Err(err) => {
                return json!({"ok": false, "problems": [format!("invalid signals: {err}")], "warnings": []});
            }
        }
    } else {
        Signals::default()
    };

    let interactive = policy.with_signal_freshness(
        &policy.decide_with_models(&signals, "interactive", &models),
        stale,
    );
    let background = policy.with_signal_freshness(
        &policy.decide_with_models(&signals, "background", &models),
        stale,
    );
    let vision = policy.with_signal_freshness(&policy.decide_vision(&signals, "vision"), stale);
    let voice = policy.with_signal_freshness(&policy.decide_voice(&signals, "voice"), stale);
    let decision = if job_class == "background" {
        &background
    } else {
        &interactive
    };
    let rank = [
        decision_rank(&interactive, &policy),
        decision_rank(&background, &policy),
        i32::from(vision.allowed),
        i32::from(voice.allowed),
    ];
    let surplus = surplus_w(&signals, &policy);
    json!({
        "ok": problems.is_empty(),
        "signals": signals,
        "sample_timestamp": sample_ts,
        "surplus_w": surplus,
        "decision": decision,
        "interactive": interactive,
        "background": background,
        "vision": vision,
        "voice": voice,
        "rank": rank,
        "policy": policy,
        "problems": problems,
        "warnings": warnings,
    })
}

pub(crate) fn run_eval_policy() -> i32 {
    use std::io::{BufRead, Write};
    let stdin = std::io::stdin();
    let stdout = std::io::stdout();
    let mut out = stdout.lock();
    for line in stdin.lock().lines() {
        let line = match line {
            Ok(l) => l,
            Err(err) => {
                eprintln!("eval-policy read error: {err}");
                return 1;
            }
        };
        if line.trim().is_empty() {
            continue;
        }
        let response = match serde_json::from_str::<Value>(&line) {
            Ok(val) => eval_policy_row(&val),
            Err(err) => json!({
                "ok": false,
                "problems": [format!("invalid JSON input: {err}")],
                "warnings": [],
            }),
        };
        if writeln!(out, "{response}").is_err() || out.flush().is_err() {
            return 1;
        }
    }
    0
}

#[derive(serde::Deserialize)]
struct FleetEvalInput {
    request: DispatchRequest,
    workers: Vec<Worker>,
    #[serde(alias = "maxCap", alias = "max_cap")]
    max_cap: i32,
    #[serde(alias = "includeOnDemand", alias = "include_on_demand")]
    include_on_demand: bool,
}

fn eval_fleet_row(row: &Value) -> Result<Value, String> {
    let input: FleetEvalInput =
        serde_json::from_value(row.clone()).map_err(|err| format!("invalid fleet input: {err}"))?;
    let selected = select_worker(&input.request, &input.workers).map(|idx| input.workers[idx].id);
    let auto_workers = auto_concurrency(&input.workers, input.max_cap, input.include_on_demand);
    Ok(json!({
        "selected": selected,
        "autoWorkers": auto_workers,
    }))
}

pub(crate) fn run_eval_fleet() -> i32 {
    use std::io::{BufRead, Write};
    let stdin = std::io::stdin();
    let stdout = std::io::stdout();
    let mut out = stdout.lock();
    for line in stdin.lock().lines() {
        let line = match line {
            Ok(l) => l,
            Err(err) => {
                eprintln!("eval-fleet read error: {err}");
                return 1;
            }
        };
        if line.trim().is_empty() {
            continue;
        }
        let parsed: Value = match serde_json::from_str(&line) {
            Ok(val) => val,
            Err(err) => {
                eprintln!("eval-fleet invalid JSON: {err}");
                return 1;
            }
        };
        let response = match eval_fleet_row(&parsed) {
            Ok(res) => res,
            Err(err) => {
                eprintln!("eval-fleet error: {err}");
                return 1;
            }
        };
        if writeln!(out, "{response}").is_err() || out.flush().is_err() {
            return 1;
        }
    }
    0
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::http_util::random_hex;
    use fluxibri_gate::telemetry::signals_from;

    fn args(values: &[&str]) -> std::io::Result<Args> {
        parse_args(values.iter().map(|value| value.to_string()))
    }

    #[test]
    fn startup_requires_an_explicit_mode_flag() {
        assert!(args(&[]).is_err());
        assert!(args(&["--experimental"]).is_ok());
        assert!(args(&["--production"]).is_ok());
        assert!(args(&["--experimental", "--production"]).is_err());
    }

    #[test]
    fn validates_cli_and_honours_bind_and_port() {
        let parsed = args(&["--experimental", "--bind", "127.0.0.2", "--port", "8123"]).unwrap();
        assert_eq!(parsed.bind.as_deref(), Some("127.0.0.2"));
        assert_eq!(parsed.port, Some(8123));
        let production = args(&["--production", "--bind", "127.0.0.1", "--port", "8091"]).unwrap();
        assert!(production.production);
        assert_eq!(production.port, Some(8091));
        for invalid in [
            vec!["--experimental", "--port", "0"],
            vec!["--experimental", "--port", "65536"],
            vec!["--experimental", "--bind"],
            vec!["--experimental", "--env"],
            vec!["--experimental", "--unexpected"],
        ] {
            assert!(args(&invalid).is_err());
        }
    }

    #[test]
    fn env_file_loads_sibling_network_profile_and_rewrites_channels() {
        let directory = std::env::temp_dir().join(format!("fluxibri-rust-env-{}", random_hex(4)));
        std::fs::create_dir_all(&directory).unwrap();
        let env_path = directory.join("powergate.env");
        let network_path = directory.join("network.json");
        std::fs::write(
            &network_path,
            r#"{"mode":"tailscale","hosts":{"pi.local":"100.80.32.11"}}"#,
        )
        .unwrap();
        std::fs::write(
            &env_path,
            "POWERGATE_MODE=off\nCHANNELS_JSON={\"text\":{\"base\":\"http://pi.local:8080/v1\",\"capability\":\"text\"}}\n",
        )
        .unwrap();
        let pairs = config::load_env_file(env_path.to_str().unwrap()).unwrap();
        let cfg = config::config_from_pairs_with_env_file(&pairs, Some(&env_path)).unwrap();
        assert_eq!(cfg.network_profile.mode, "tailscale");
        assert_eq!(cfg.channels["text"].base, "http://100.80.32.11:8080/v1");
        let _ = std::fs::remove_dir_all(&directory);
    }

    #[test]
    fn explicit_missing_env_file_is_an_error() {
        let parsed = args(&["--experimental", "--env", "/nonexistent/fluxibri-env"]).unwrap();
        assert!(config::load_env_file(parsed.env_path.as_deref().unwrap()).is_err());
    }

    #[test]
    fn isolates_experimental_port_and_requires_loopback_in_both_modes() {
        let mut cfg = GateConfig::default();
        assert_eq!(cfg.port, 8091);
        assert!(validate_isolation(&cfg, false).is_err());
        assert!(validate_isolation(&cfg, true).is_ok());
        cfg.port = 18091;
        assert!(validate_isolation(&cfg, false).is_ok());
        assert!(validate_isolation(&cfg, true).is_ok());
        cfg.bind = "0.0.0.0".into();
        assert!(validate_isolation(&cfg, true).is_err());
        assert!(validate_isolation(&cfg, false).is_err());
        cfg.bind = "127.0.0.2".into();
        assert!(validate_isolation(&cfg, false).is_ok());
        assert!(validate_isolation(&cfg, true).is_ok());
    }

    #[test]
    fn cli_submodes_are_mutually_exclusive_and_validate_cleanly() {
        assert!(args(&["--check"]).is_ok());
        assert!(args(&["--check", "--env", "-", "--env-only", "--json"]).is_ok());
        assert!(args(&[
            "--check",
            "--env-file",
            "/tmp/x.env",
            "--network",
            "/tmp/n.json"
        ])
        .is_ok());
        assert!(args(&["--eval-policy"]).is_ok());
        assert!(args(&["--eval-fleet"]).is_ok());
        for bad in [
            vec!["--check", "--production"],
            vec!["--check", "--experimental"],
            vec!["--check", "--eval-policy"],
            vec!["--eval-policy", "--eval-fleet"],
            vec!["--production", "--json"],
            vec!["--production", "--env-only"],
            vec!["--check", "--port", "8091"],
            vec!["--check", "--bind", "127.0.0.1"],
            vec!["--eval-policy", "--env", "-"],
            vec!["--eval-fleet", "--network", "/tmp/n.json"],
        ] {
            assert!(args(&bad).is_err(), "expected CLI rejection for {bad:?}");
        }

        // Valid --check --json --env-only from stdin text.
        let parsed = args(&["--check", "--env", "-", "--env-only", "--json"]).unwrap();
        let (code, stdout, stderr) = run_check(
            &parsed,
            Some("POWERGATE_MODE=off\nUPSTREAM_BASE=http://127.0.0.1:8090/v1\n"),
        );
        assert_eq!(code, 0, "stderr={stderr}");
        assert!(stderr.is_empty());
        let data: Value = serde_json::from_str(&stdout).unwrap();
        assert_eq!(data["ok"], true);
        assert_eq!(data["mode"], "off");
        assert_eq!(data["port"], 8091);
        assert_eq!(data["default_channel"], "text");
        assert_eq!(data["upstream"], "http://127.0.0.1:8090/v1");
        assert_eq!(data["network_profile"]["mode"], "lan");

        // Invalid config fails closed with exit 1 and JSON problems list.
        let (bad_code, bad_stdout, _) = run_check(
            &parsed,
            Some("POWERGATE_PORT=free\nENERGY_ENDPOINT=http://127.0.0.1:9123/energy\n"),
        );
        assert_eq!(bad_code, 1);
        let bad_data: Value = serde_json::from_str(&bad_stdout).unwrap();
        assert_eq!(bad_data["ok"], false);
        assert!(bad_data["problems"][0]
            .as_str()
            .unwrap()
            .contains("POWERGATE_PORT must be a number"));

        // Human summary mode.
        let human_args = args(&["--check", "--env", "-", "--env-only"]).unwrap();
        let (h_code, h_out, _) = run_check(&human_args, Some("POWERGATE_MODE=off\n"));
        assert_eq!(h_code, 0);
        assert!(h_out.contains("powergate config ok"));
        assert!(h_out.contains("127.0.0.1:8091"));
    }

    #[test]
    fn eval_policy_and_eval_fleet_rows_return_exact_contract() {
        let row = eval_policy_row(&json!({
            "payload": {"pv_w": 1000, "load_w": 100, "battery_soc": 50, "extra_key": 1},
            "job_class": "interactive",
        }));
        assert_eq!(row["ok"], true);
        assert_eq!(row["surplus_w"], 800.0);
        assert_eq!(row["decision"]["allowed"], true);
        assert_eq!(row["decision"]["tier"], "large");
        assert_eq!(row["rank"], json!([2, 0, 1, 1]));
        assert_eq!(row["warnings"], json!(["unused keys: extra_key"]));

        let stale = eval_policy_row(&json!({
            "signals": {"pv_w": 2000.0, "load_w": 100.0, "battery_soc": 80.0},
            "stale": true,
        }));
        assert_eq!(stale["ok"], true);
        assert_eq!(stale["rank"], json!([0, 0, 0, 0]));
        assert_eq!(stale["decision"]["reason"], "stale power signal");

        let fleet_out = eval_fleet_row(&json!({
            "request": {"isImage": false, "metered": true, "single": false, "availableW": 200, "reservedW": 0, "anyActive": false, "ordered": true},
            "workers": [
                {"id": 0, "hostGroup": 0, "capabilityOk": true, "online": true, "activeSlots": 0, "maxSlots": 2, "drawW": 80, "additionalW": 80, "onDemand": false, "backendRunning": true, "hostImageBusy": false, "hostVoiceYield": false, "hostAnyBusy": false, "qualityRank": 0, "latencyBucket": 0},
                {"id": 1, "hostGroup": 1, "capabilityOk": true, "online": true, "activeSlots": 0, "maxSlots": 1, "drawW": 100, "additionalW": 100, "onDemand": true, "backendRunning": false, "hostImageBusy": false, "hostVoiceYield": false, "hostAnyBusy": false, "qualityRank": 1, "latencyBucket": 1},
            ],
            "maxCap": 8,
            "includeOnDemand": false,
        }))
        .unwrap();
        assert_eq!(fleet_out, json!({"selected": 0, "autoWorkers": 2}));
    }

    #[test]
    fn telemetry_bridge_parses_the_canonical_plant_fields() {
        let signals = signals_from(&json!({"pv_w": 600.0, "load_w": 100.0})).unwrap();
        assert_eq!(signals.pv_w, 600.0);
    }
}
