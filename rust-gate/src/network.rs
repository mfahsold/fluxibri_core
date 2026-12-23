//! Network profile and endpoint rewriting — port of `powergate/network.py`.
//!
//! The profile maps LAN worker hostnames to Tailscale addresses when the
//! household switches networking mode. Validation and revision hashing match
//! the Python gate so `/network` and endpoint rewriting stay interchangeable.

use reqwest::Url;
use serde_json::{json, Value};
use std::collections::BTreeMap;
use std::fs;
use std::net::{IpAddr, Ipv4Addr, Ipv6Addr};
use std::path::Path;

pub const FILE_LIMIT: usize = 16_384;

#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct NetworkProfile {
    pub mode: String,
    pub hosts: BTreeMap<String, String>,
}

impl NetworkProfile {
    pub fn lan() -> Self {
        NetworkProfile {
            mode: "lan".to_string(),
            hosts: BTreeMap::new(),
        }
    }

    /// API view returned by `GET /network` and stored in Settings.
    pub fn active(&self) -> Value {
        let hosts = if self.mode == "tailscale" {
            &self.hosts
        } else {
            &BTreeMap::new()
        };
        let mut rendered = String::from("{");
        for (index, (key, value)) in hosts.iter().enumerate() {
            if index > 0 {
                rendered.push_str(", ");
            }
            rendered.push_str(&json!(key).to_string());
            rendered.push_str(": ");
            rendered.push_str(&json!(value).to_string());
        }
        rendered.push('}');
        json!({
            "mode": self.mode,
            "revision": sha256_hex(rendered.as_bytes()),
        })
    }
}

fn in_tailnets(ip: IpAddr) -> bool {
    match ip {
        IpAddr::V4(v4) => {
            let [a, b, _, _] = v4.octets();
            a == 100 && (b & 0xc0) == 64
        }
        IpAddr::V6(v6) => {
            let segments = v6.segments();
            segments[0] == 0xfd7a
                && segments[1] == 0x115c
                && segments[2] == 0xa1e0
                && segments[3] == 0
        }
    }
}

fn in_lan_nets(ip: IpAddr) -> bool {
    match ip {
        IpAddr::V4(v4) => {
            let [a, b, _, _] = v4.octets();
            a == 10 || (a == 172 && (16..=31).contains(&b)) || (a == 192 && b == 168)
        }
        IpAddr::V6(v6) => (v6.segments()[0] & 0xfe00) == 0xfc00,
    }
}

fn valid_label(label: &str) -> bool {
    if label.is_empty() || label.len() > 63 {
        return false;
    }
    let bytes = label.as_bytes();
    if !bytes[0].is_ascii_lowercase() && !bytes[0].is_ascii_digit() {
        return false;
    }
    if !bytes[bytes.len() - 1].is_ascii_lowercase() && !bytes[bytes.len() - 1].is_ascii_digit() {
        return false;
    }
    bytes
        .iter()
        .all(|ch| ch.is_ascii_lowercase() || ch.is_ascii_digit() || *ch == b'-')
}

fn normalize_address(ip: IpAddr) -> String {
    match ip {
        IpAddr::V4(v4) => Ipv4Addr::from(v4.octets()).to_string(),
        IpAddr::V6(v6) => Ipv6Addr::from(v6.octets()).to_string(),
    }
}

fn host(value: &Value, tailnet: bool) -> Result<String, String> {
    let label = if tailnet { "Tailscale" } else { "LAN" };
    let text = value
        .as_str()
        .ok_or_else(|| format!("{label} host must be text."))?;
    let trimmed = text.trim().to_lowercase();
    let host = trimmed.strip_suffix('.').unwrap_or(&trimmed);
    if let Ok(ip) = host.parse::<IpAddr>() {
        let allowed = if tailnet {
            in_tailnets(ip)
        } else {
            (in_lan_nets(ip) || in_tailnets(ip)) && !in_tailnets(ip)
        };
        if allowed {
            return Ok(normalize_address(ip));
        }
    } else if !tailnet && host != "localhost" && host.len() <= 253 {
        let parts: Vec<&str> = host.split('.').collect();
        let last = parts.last().copied().unwrap_or("");
        let last_numeric = !last.is_empty() && last.chars().all(|ch| ch.is_ascii_digit());
        let suffix_ok = parts.len() == 1
            || host.ends_with(".local")
            || host.ends_with(".lan")
            || host.ends_with(".home")
            || host.ends_with(".home.arpa")
            || host.ends_with(".internal");
        if !last_numeric && suffix_ok && parts.iter().all(|part| valid_label(part)) {
            return Ok(host.to_string());
        }
    }
    if tailnet {
        Err("Use the device's Tailscale IPv4 or IPv6 address.".into())
    } else {
        Err("Use a private LAN address or local hostname. Loopback and URLs are excluded.".into())
    }
}

pub fn lan_host(value: &Value) -> Result<String, String> {
    host(value, false)
}

pub fn validate(value: &Value) -> Result<NetworkProfile, String> {
    let object = value
        .as_object()
        .ok_or_else(|| "Network settings require a mode and a hosts object.".to_string())?;
    if object.len() != 2 || !object.contains_key("mode") || !object.contains_key("hosts") {
        return Err("Network settings require a mode and a hosts object.".into());
    }
    let mode = object
        .get("mode")
        .and_then(Value::as_str)
        .filter(|mode| *mode == "lan" || *mode == "tailscale")
        .ok_or_else(|| "Choose LAN or Tailscale.".to_string())?;
    let raw_hosts = object
        .get("hosts")
        .and_then(Value::as_object)
        .ok_or_else(|| "Supply up to 64 host mappings.".to_string())?;
    if raw_hosts.len() > 64 {
        return Err("Supply up to 64 host mappings.".into());
    }
    let mut hosts = BTreeMap::new();
    for (original, new) in raw_hosts {
        let key = lan_host(&Value::String(original.clone()))?;
        if hosts.contains_key(&key) {
            return Err("Each LAN host can appear once.".into());
        }
        let target = host(new, true)?;
        hosts.insert(key, target);
    }
    Ok(NetworkProfile {
        mode: mode.to_string(),
        hosts,
    })
}

pub fn load(path: Option<&Path>) -> Result<NetworkProfile, String> {
    let Some(path) = path else {
        return Ok(NetworkProfile::lan());
    };
    let raw = match fs::read(path) {
        Ok(raw) => raw,
        Err(error) if error.kind() == std::io::ErrorKind::NotFound => {
            return Ok(NetworkProfile::lan())
        }
        Err(_) => return Err("Could not read the network settings file.".into()),
    };
    if raw.len() > FILE_LIMIT {
        return Err("The network settings file is too large.".into());
    }
    let value: Value =
        serde_json::from_slice(&raw).map_err(|_| "The network settings file is invalid JSON.")?;
    validate(&value)
}

/// Resolve the profile path the same way Python `config.load` does:
/// `FLUXIBRI_NETWORK_CONFIG` wins, then an env file's sibling `network.json`.
pub fn profile_path(explicit: Option<&str>, env_file: Option<&Path>) -> Option<std::path::PathBuf> {
    if let Some(raw) = explicit {
        if !raw.is_empty() {
            return Some(Path::new(raw).to_path_buf());
        }
    }
    env_file.and_then(|path| path.parent().map(|parent| parent.join("network.json")))
}

pub fn endpoint(url: &str, profile: &NetworkProfile) -> Result<String, String> {
    if url.is_empty() || profile.mode != "tailscale" {
        return Ok(url.to_string());
    }
    let parsed = Url::parse(url).map_err(|_| "invalid worker URL".to_string())?;
    let raw_host = parsed
        .host_str()
        .unwrap_or("")
        .trim_end_matches('.')
        .to_lowercase();
    let host_key = raw_host
        .parse::<IpAddr>()
        .map(normalize_address)
        .unwrap_or(raw_host);
    let Some(target) = profile.hosts.get(&host_key) else {
        return Ok(url.to_string());
    };
    if !parsed.username().is_empty() || parsed.password().is_some() {
        return Err("A mapped worker URL must not contain credentials.".into());
    }
    let mut rewritten = parsed.clone();
    let serialized = if target.contains(':') {
        format!("[{target}]")
    } else {
        target.clone()
    };
    rewritten
        .set_host(Some(serialized.as_str()))
        .map_err(|_| "invalid mapped worker host".to_string())?;
    Ok(rewritten.to_string())
}

pub fn is_tailnet(url: &str) -> bool {
    let Ok(parsed) = Url::parse(url) else {
        return false;
    };
    let Some(host_text) = parsed.host_str() else {
        return false;
    };
    let host = host_text
        .trim_start_matches('[')
        .trim_end_matches(']');
    host.parse::<IpAddr>().map(in_tailnets).unwrap_or(false)
}

// Small SHA-256 implementation for the profile revision (no extra dependency).
pub fn sha256_hex(input: &[u8]) -> String {
    const K: [u32; 64] = [
        0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4,
        0xab1c5ed5, 0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe,
        0x9bdc06a7, 0xc19bf174, 0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f,
        0x4a7484aa, 0x5cb0a9dc, 0x76f988da, 0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7,
        0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967, 0x27b70a85, 0x2e1b2138, 0x4d2c6dfc,
        0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85, 0xa2bfe8a1, 0xa81a664b,
        0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070, 0x19a4c116,
        0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
        0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7,
        0xc67178f2,
    ];
    let mut data = input.to_vec();
    let bit_len = (data.len() as u64).wrapping_mul(8);
    data.push(0x80);
    while data.len() % 64 != 56 {
        data.push(0);
    }
    data.extend_from_slice(&bit_len.to_be_bytes());
    let mut h: [u32; 8] = [
        0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab,
        0x5be0cd19,
    ];
    for chunk in data.chunks_exact(64) {
        let mut w = [0u32; 64];
        for (index, word) in chunk.chunks_exact(4).enumerate() {
            w[index] = u32::from_be_bytes([word[0], word[1], word[2], word[3]]);
        }
        for index in 16..64 {
            let s0 = w[index - 15].rotate_right(7)
                ^ w[index - 15].rotate_right(18)
                ^ (w[index - 15] >> 3);
            let s1 = w[index - 2].rotate_right(17)
                ^ w[index - 2].rotate_right(19)
                ^ (w[index - 2] >> 10);
            w[index] = w[index - 16]
                .wrapping_add(s0)
                .wrapping_add(w[index - 7])
                .wrapping_add(s1);
        }
        let [mut a, mut b, mut c, mut d, mut e, mut f, mut g, mut hh] = h;
        for index in 0..64 {
            let s1 = e.rotate_right(6) ^ e.rotate_right(11) ^ e.rotate_right(25);
            let ch = (e & f) ^ ((!e) & g);
            let temp1 = hh
                .wrapping_add(s1)
                .wrapping_add(ch)
                .wrapping_add(K[index])
                .wrapping_add(w[index]);
            let s0 = a.rotate_right(2) ^ a.rotate_right(13) ^ a.rotate_right(22);
            let maj = (a & b) ^ (a & c) ^ (b & c);
            let temp2 = s0.wrapping_add(maj);
            hh = g;
            g = f;
            f = e;
            e = d.wrapping_add(temp1);
            d = c;
            c = b;
            b = a;
            a = temp1.wrapping_add(temp2);
        }
        h[0] = h[0].wrapping_add(a);
        h[1] = h[1].wrapping_add(b);
        h[2] = h[2].wrapping_add(c);
        h[3] = h[3].wrapping_add(d);
        h[4] = h[4].wrapping_add(e);
        h[5] = h[5].wrapping_add(f);
        h[6] = h[6].wrapping_add(g);
        h[7] = h[7].wrapping_add(hh);
    }
    h.iter().map(|word| format!("{word:08x}")).collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn validates_lan_and_tailnet_mappings() {
        let profile = validate(&json!({
            "mode": "tailscale",
            "hosts": {"pi.local": "100.80.32.11", "meter.local": "fd7a:115c:a1e0::3"}
        }))
        .unwrap();
        assert_eq!(profile.hosts["pi.local"], "100.80.32.11");
        for bad in [
            json!({"mode": "tailscale", "hosts": {"localhost": "100.80.32.11"}}),
            json!({"mode": "tailscale", "hosts": {"pi.local": "1.1.1.1"}}),
            json!({"mode": "tailscale", "hosts": {"pi.local": "web.tailnet.ts.net"}}),
            json!({"mode": "tailscale", "hosts": {"pi.local": "100.80.32.11:8080"}}),
        ] {
            assert!(validate(&bad).is_err(), "{bad}");
        }
    }

    #[test]
    fn rewrites_mapped_endpoints_and_keeps_loopback() {
        let profile = NetworkProfile {
            mode: "tailscale".into(),
            hosts: [
                ("pi.local".to_string(), "100.80.32.11".to_string()),
                ("meter.local".to_string(), "fd7a:115c:a1e0::3".to_string()),
            ]
            .into_iter()
            .collect(),
        };
        assert_eq!(
            endpoint("http://meter.local:9123/energy", &profile).unwrap(),
            "http://[fd7a:115c:a1e0::3]:9123/energy"
        );
        assert_eq!(
            endpoint("http://127.0.0.1:8091/power", &profile).unwrap(),
            "http://127.0.0.1:8091/power"
        );
        assert!(endpoint("http://user@pi.local:8080/v1", &profile).is_err());
    }

    #[test]
    fn revision_matches_python_json_format() {
        let profile = NetworkProfile {
            mode: "tailscale".into(),
            hosts: [("pi.local".to_string(), "100.80.32.11".to_string())]
                .into_iter()
                .collect(),
        };
        let active = profile.active();
        assert_eq!(
            active["revision"],
            sha256_hex(br#"{"pi.local": "100.80.32.11"}"#)
        );
        assert_eq!(
            sha256_hex(b""),
            "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
        );
    }
}
