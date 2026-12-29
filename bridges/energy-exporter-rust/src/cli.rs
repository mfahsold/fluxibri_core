//! CLI argument parsing and source resolution with exact parity to `scripts/grid_energy_exporter.py`.

use crate::cache::{SourceKind, SourceSpec};
use crate::url_util::{validate_bind_host, validate_upstream_url};
use crate::{
    DEFAULT_CACHE_S, DEFAULT_HOST, DEFAULT_LOAD_W, DEFAULT_MAX_AGE_S, DEFAULT_PORT,
    DEFAULT_TIMEOUT_S,
};

#[derive(Clone, Debug, PartialEq)]
pub struct CliConfig {
    pub host: String,
    pub allow_non_loopback: bool,
    pub port: u16,
    pub sources: Vec<SourceSpec>,
    pub cache_s: f64,
    pub max_age_s: f64,
    pub timeout_s: f64,
    pub default_load_w: f64,
    pub once: bool,
}

#[derive(Clone, Debug, PartialEq)]
pub enum CliAction {
    Help(String),
    Run(CliConfig),
}

pub fn help_text() -> String {
    format!(
        "usage: fluxibri-energy-exporter [OPTIONS]\n\
\n\
Serve Powergate's /energy v2 contract from renewable grid and local evcc\n\
sources (fail-closed if any configured source fails or goes stale).\n\
\n\
options:\n\
  -h, --help                   show this help message and exit\n\
  --host HOST                  bind address (loopback only by default; default: {DEFAULT_HOST})\n\
  --allow-non-loopback         explicitly permit binding --host to a non-loopback address\n\
  --port PORT                  listen port (default: {DEFAULT_PORT})\n\
  --energy-charts-url URL      Fraunhofer Energy-Charts /ren_share_forecast or /signal URL\n\
  --energy-charts-country CC   shorthand Energy-Charts country code (e.g. de, at, fr)\n\
  --smard-renewable-url URL, --smard-url URL\n\
                               Bundesnetzagentur SMARD renewable generation series URL\n\
                               (pair with --smard-total-url)\n\
  --smard-total-url URL        Bundesnetzagentur SMARD total load/generation series URL\n\
                               (pair with --smard-renewable-url)\n\
  --smard-price-url URL        Bundesnetzagentur SMARD day-ahead wholesale price series URL (EUR/MWh)\n\
  --awattar-url URL            aWATTar /v1/marketdata URL\n\
  --awattar-region REGION      shorthand aWATTar region (de or at)\n\
  --evcc-url URL               local evcc /api/state URL (combined with grid signals if both set)\n\
  --cache-s SECONDS            upstream cache TTL in seconds (default: {DEFAULT_CACHE_S})\n\
  --max-age-s SECONDS          maximum reading staleness before failing closed;\n\
                               align Powergate ENERGY_STALE_MAX to this value (default: {DEFAULT_MAX_AGE_S})\n\
  --timeout SECONDS            upstream HTTP socket timeout in seconds (max 10; default: {DEFAULT_TIMEOUT_S})\n\
  --default-load-w WATTS       fallback load_w in grid-only mode (default: {DEFAULT_LOAD_W})\n\
  --once                       fetch once, print /energy JSON to stdout, and exit\n\
\n\
Powergate alignment: Powergate defaults to ENERGY_STALE_MAX=30 for fast local\n\
meters. When consuming 15-minute Energy-Charts/SMARD slots or 300s cached\n\
aWATTar/evcc readings from this exporter, set ENERGY_STALE_MAX=900 (matching\n\
--max-age-s 900; or 3600 for hourly SMARD price feeds) and\n\
POLICY_JSON='{{\"allow_green_grid\": true}}'.\n"
    )
}

fn valid_country_code(code: &str) -> bool {
    (2..=4).contains(&code.len()) && code.bytes().all(|b| b.is_ascii_lowercase())
}

fn take_value<'a>(
    flag: &str,
    inline: Option<&'a str>,
    args: &'a [String],
    idx: &mut usize,
) -> Result<&'a str, String> {
    if let Some(val) = inline {
        return Ok(val);
    }
    *idx += 1;
    args.get(*idx)
        .map(String::as_str)
        .ok_or_else(|| format!("{flag} requires a value"))
}

fn parse_f64_arg(flag: &str, raw: &str) -> Result<f64, String> {
    let v = raw
        .trim()
        .parse::<f64>()
        .map_err(|_| format!("invalid {flag}: '{raw}'"))?;
    if !v.is_finite() {
        return Err(format!("invalid {flag}: must be finite"));
    }
    Ok(v)
}

pub fn parse_args<I, S>(iter: I) -> Result<CliAction, String>
where
    I: IntoIterator<Item = S>,
    S: Into<String>,
{
    let args: Vec<String> = iter.into_iter().map(Into::into).collect();
    let mut host = DEFAULT_HOST.to_string();
    let mut allow_non_loopback = false;
    let mut port: u16 = DEFAULT_PORT;
    let mut energy_charts_url = String::new();
    let mut energy_charts_country = String::new();
    let mut smard_renewable_url = String::new();
    let mut smard_total_url = String::new();
    let mut smard_price_url = String::new();
    let mut awattar_url = String::new();
    let mut awattar_region = String::new();
    let mut evcc_url = String::new();
    let mut cache_s = DEFAULT_CACHE_S;
    let mut max_age_s = DEFAULT_MAX_AGE_S;
    let mut timeout_s = DEFAULT_TIMEOUT_S;
    let mut default_load_w = DEFAULT_LOAD_W;
    let mut once = false;

    let mut idx = 0;
    while idx < args.len() {
        let raw_arg = &args[idx];
        let (flag, inline) = match raw_arg.split_once('=') {
            Some((k, v)) if k.starts_with("--") => (k, Some(v)),
            _ => (raw_arg.as_str(), None),
        };
        match flag {
            "-h" | "--help" => return Ok(CliAction::Help(help_text())),
            "--allow-non-loopback" => {
                if inline.is_some() {
                    return Err("--allow-non-loopback takes no value".to_string());
                }
                allow_non_loopback = true;
            }
            "--once" => {
                if inline.is_some() {
                    return Err("--once takes no value".to_string());
                }
                once = true;
            }
            "--host" => host = take_value(flag, inline, &args, &mut idx)?.to_string(),
            "--port" => {
                let raw = take_value(flag, inline, &args, &mut idx)?;
                let parsed: i64 = raw
                    .trim()
                    .parse()
                    .map_err(|_| format!("--port must be between 0 and 65535 (got '{raw}')"))?;
                if !(0..=65535).contains(&parsed) {
                    return Err("--port must be between 0 and 65535".to_string());
                }
                port = parsed as u16;
            }
            "--energy-charts-url" => {
                energy_charts_url = take_value(flag, inline, &args, &mut idx)?.to_string();
            }
            "--energy-charts-country" => {
                energy_charts_country = take_value(flag, inline, &args, &mut idx)?.to_string();
            }
            "--smard-renewable-url" | "--smard-url" => {
                smard_renewable_url = take_value(flag, inline, &args, &mut idx)?.to_string();
            }
            "--smard-total-url" => {
                smard_total_url = take_value(flag, inline, &args, &mut idx)?.to_string();
            }
            "--smard-price-url" => {
                smard_price_url = take_value(flag, inline, &args, &mut idx)?.to_string();
            }
            "--awattar-url" => {
                awattar_url = take_value(flag, inline, &args, &mut idx)?.to_string();
            }
            "--awattar-region" => {
                awattar_region = take_value(flag, inline, &args, &mut idx)?.to_string();
            }
            "--evcc-url" => {
                evcc_url = take_value(flag, inline, &args, &mut idx)?.to_string();
            }
            "--cache-s" => {
                let raw = take_value(flag, inline, &args, &mut idx)?;
                cache_s = parse_f64_arg(flag, raw)?;
            }
            "--max-age-s" => {
                let raw = take_value(flag, inline, &args, &mut idx)?;
                max_age_s = parse_f64_arg(flag, raw)?;
            }
            "--timeout" => {
                let raw = take_value(flag, inline, &args, &mut idx)?;
                timeout_s = parse_f64_arg(flag, raw)?;
            }
            "--default-load-w" => {
                let raw = take_value(flag, inline, &args, &mut idx)?;
                default_load_w = parse_f64_arg(flag, raw)?;
            }
            other => return Err(format!("unrecognized argument: {other}")),
        }
        idx += 1;
    }

    let bind_host = validate_bind_host(&host, allow_non_loopback)?;

    // Resolve sources in exact merge priority order (local evcc meter first).
    let mut sources: Vec<SourceSpec> = Vec::new();
    if !evcc_url.is_empty() {
        sources.push(SourceSpec::single(
            SourceKind::Evcc,
            validate_upstream_url(&evcc_url)?,
        ));
    }

    if !energy_charts_url.is_empty() && !energy_charts_country.is_empty() {
        return Err(
            "specify only one of --energy-charts-url or --energy-charts-country".to_string(),
        );
    }
    let resolved_ec_url = if !energy_charts_url.is_empty() {
        Some(validate_upstream_url(&energy_charts_url)?)
    } else if !energy_charts_country.is_empty() {
        let code = energy_charts_country.trim().to_ascii_lowercase();
        if !valid_country_code(&code) {
            return Err(format!(
                "invalid --energy-charts-country '{code}' (expected 2-4 lowercase letters)"
            ));
        }
        Some(format!(
            "https://api.energy-charts.info/ren_share_forecast?country={code}"
        ))
    } else {
        None
    };
    if let Some(url) = resolved_ec_url {
        sources.push(SourceSpec::single(SourceKind::EnergyCharts, url));
    }

    if smard_renewable_url.is_empty() != smard_total_url.is_empty() {
        return Err(
            "--smard-renewable-url/--smard-url and --smard-total-url must be specified together"
                .to_string(),
        );
    }
    if !smard_renewable_url.is_empty() && !smard_total_url.is_empty() {
        sources.push(SourceSpec::smard_renewable(
            validate_upstream_url(&smard_renewable_url)?,
            validate_upstream_url(&smard_total_url)?,
        ));
    }

    if !awattar_url.is_empty() && !awattar_region.is_empty() {
        return Err("specify only one of --awattar-url or --awattar-region".to_string());
    }
    let resolved_aw_url = if !awattar_url.is_empty() {
        Some(validate_upstream_url(&awattar_url)?)
    } else if !awattar_region.is_empty() {
        let region = awattar_region.trim().to_ascii_lowercase();
        match region.as_str() {
            "de" => Some("https://api.awattar.de/v1/marketdata".to_string()),
            "at" => Some("https://api.awattar.at/v1/marketdata".to_string()),
            _ => {
                return Err(format!(
                    "unsupported --awattar-region '{region}' (use de or at)"
                ));
            }
        }
    } else {
        None
    };
    if let Some(url) = resolved_aw_url {
        sources.push(SourceSpec::single(SourceKind::Awattar, url));
    }

    if !smard_price_url.is_empty() {
        sources.push(SourceSpec::single(
            SourceKind::SmardPrice,
            validate_upstream_url(&smard_price_url)?,
        ));
    }

    if sources.is_empty() {
        return Err(
            "configure at least one source (--energy-charts-url/--energy-charts-country, \
             --smard-renewable-url + --smard-total-url, --smard-price-url, \
             --awattar-url/--awattar-region, or --evcc-url)"
                .to_string(),
        );
    }

    // Validate cache/timeout bounds upfront so CLI validation matches Python's GridEnergyCache.
    if cache_s < 0.0 || max_age_s < 0.001 || cache_s > max_age_s {
        return Err("cache_s must be >= 0 and <= max_age_s (max_age_s >= 0.001)".to_string());
    }
    if !(0.01..=10.0).contains(&timeout_s) {
        return Err("timeout_s must be between 0.01 and 10".to_string());
    }
    if default_load_w < 0.0 {
        return Err("default_load_w must be >= 0".to_string());
    }

    Ok(CliAction::Run(CliConfig {
        host: bind_host,
        allow_non_loopback,
        port,
        sources,
        cache_s,
        max_age_s,
        timeout_s,
        default_load_w,
        once,
    }))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn resolves_shorthands_aliases_and_merge_priority_order() {
        let action = parse_args([
            "--smard-price-url",
            "http://127.0.0.1:9999/smard-price",
            "--awattar-region",
            "de",
            "--smard-url",
            "http://127.0.0.1:9999/smard-ren",
            "--smard-total-url",
            "http://127.0.0.1:9999/smard-total",
            "--energy-charts-country=DE",
            "--evcc-url",
            "http://127.0.0.1:7070/api/state",
            "--once",
        ])
        .unwrap();

        let CliAction::Run(cfg) = action else {
            panic!("expected Run");
        };
        assert!(cfg.once);
        assert_eq!(cfg.host, "127.0.0.1");
        assert_eq!(cfg.port, 9102);
        let kinds: Vec<SourceKind> = cfg.sources.iter().map(|s| s.kind).collect();
        assert_eq!(
            kinds,
            vec![
                SourceKind::Evcc,
                SourceKind::EnergyCharts,
                SourceKind::SmardRenewable,
                SourceKind::Awattar,
                SourceKind::SmardPrice,
            ]
        );
        assert_eq!(
            cfg.sources[1].url,
            "https://api.energy-charts.info/ren_share_forecast?country=de"
        );
        assert_eq!(
            cfg.sources[2].total_url.as_deref(),
            Some("http://127.0.0.1:9999/smard-total")
        );
        assert_eq!(cfg.sources[3].url, "https://api.awattar.de/v1/marketdata");
    }

    #[test]
    fn rejects_invalid_flags_and_incomplete_smard_pairs() {
        let cases: &[&[&str]] = &[
            &["--once"],
            &["--host", "0.0.0.0", "--energy-charts-country", "de", "--once"],
            &["--timeout", "15", "--energy-charts-country", "de", "--once"],
            &["--cache-s", "1000", "--max-age-s", "900", "--energy-charts-country", "de", "--once"],
            &["--energy-charts-url", "ftp://127.0.0.1/x", "--once"],
            &[
                "--energy-charts-url",
                "http://127.0.0.1:9999/a",
                "--energy-charts-country",
                "de",
                "--once",
            ],
            &["--smard-renewable-url", "http://127.0.0.1:9999/ren", "--once"],
            &["--smard-url", "http://127.0.0.1:9999/ren", "--once"],
            &["--smard-total-url", "http://127.0.0.1:9999/total", "--once"],
            &["--awattar-region", "fr", "--once"],
            &["--port", "70000", "--energy-charts-country", "de"],
            &["--unknown-flag"],
        ];
        for argv in cases {
            assert!(
                parse_args(argv.iter().copied()).is_err(),
                "expected error for {argv:?}"
            );
        }
    }

    #[test]
    fn help_documents_energy_stale_max_alignment() {
        let CliAction::Help(text) = parse_args(["--help"]).unwrap() else {
            panic!("expected Help");
        };
        assert!(text.contains("ENERGY_STALE_MAX=900"));
        assert!(text.contains("--max-age-s"));
    }
}
