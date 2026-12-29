//! Bare-metal Rust `/energy` v2 renewable-grid exporter for Powergate.
//!
//! Full contract parity with `scripts/grid_energy_exporter.py`:
//! - Pure injected-clock parsers for Fraunhofer Energy-Charts, Bundesnetzagentur
//!   SMARD (renewable share + day-ahead wholesale price), aWATTar, and local `evcc`.
//! - Fail-closed hybrid merge and TTL cache (`GridEnergyCache`): every configured
//!   upstream must succeed, keep monotonic timestamps, and stay fresh within
//!   `--max-age-s` (default 900 s), or `GET /energy` returns HTTP 503
//!   `{"error":"stale_upstream"}` without ever dropping CO2 veto fields.
//! - Loopback-only HTTP server by default, bounded upstream reads (`<= 2 MiB`),
//!   socket timeouts (`<= 10 s`), zero redirects, and URL credential/query redaction.

pub mod cache;
pub mod cli;
pub mod http_client;
pub mod parsers;
pub mod server;
pub mod url_util;

pub const DEFAULT_HOST: &str = "127.0.0.1";
pub const DEFAULT_PORT: u16 = 9102;
pub const DEFAULT_CACHE_S: f64 = 300.0;
pub const DEFAULT_MAX_AGE_S: f64 = 900.0;
pub const DEFAULT_TIMEOUT_S: f64 = 5.0;
pub const MAX_TIMEOUT_S: f64 = 10.0;
pub const MAX_RESPONSE_BYTES: usize = 2 * 1024 * 1024; // 2 MiB
pub const DEFAULT_LOAD_W: f64 = 120.0;
pub const EVCC_FUTURE_SKEW_S: f64 = 5.0;
