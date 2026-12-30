//! Bind-host loopback enforcement, upstream URL validation, and log redaction.

use std::net::IpAddr;

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct ParsedUrl {
    pub scheme: String,
    pub host: String,
    pub port: Option<u16>,
    pub path: String,
    pub query: Option<String>,
}

impl ParsedUrl {
    pub fn effective_port(&self) -> u16 {
        self.port
            .unwrap_or_else(|| if self.scheme == "https" { 443 } else { 80 })
    }

    pub fn request_target(&self) -> String {
        let path = if self.path.is_empty() {
            "/"
        } else {
            self.path.as_str()
        };
        match &self.query {
            Some(q) => format!("{path}?{q}"),
            None => path.to_string(),
        }
    }

    pub fn host_header(&self) -> String {
        let host_disp = if self.host.contains(':') {
            format!("[{}]", self.host)
        } else {
            self.host.clone()
        };
        let default_port = if self.scheme == "https" { 443 } else { 80 };
        match self.port {
            Some(p) if p != 0 && p != default_port => format!("{host_disp}:{p}"),
            _ => host_disp,
        }
    }

    pub fn redacted(&self) -> String {
        let host_disp = if self.host.contains(':') {
            format!("[{}]", self.host)
        } else {
            self.host.clone()
        };
        let netloc = match self.port {
            Some(p) if p != 0 => format!("{host_disp}:{p}"),
            _ => host_disp,
        };
        let query = match &self.query {
            Some(q) if !q.is_empty() => "?<redacted>",
            _ => "",
        };
        format!("{}://{}{}{}", self.scheme, netloc, self.path, query)
    }
}

/// Restrict bind host to loopback addresses unless explicitly overridden.
pub fn validate_bind_host(host: &str, allow_non_loopback: bool) -> Result<String, String> {
    if host.bytes().any(|b| b == b'\r' || b == b'\n' || b == 0) {
        return Err("host must not contain control characters".to_string());
    }
    let cleaned = host.trim();
    if cleaned.is_empty() || cleaned.chars().any(|ch| ch.is_whitespace() || (ch as u32) < 32) {
        return Err("host must be a non-empty address without whitespace".to_string());
    }
    if cleaned.eq_ignore_ascii_case("localhost") {
        return Ok("127.0.0.1".to_string());
    }
    match cleaned.parse::<IpAddr>() {
        Ok(addr) => {
            if !allow_non_loopback && !addr.is_loopback() {
                return Err(format!(
                    "host '{cleaned}' is not loopback; pass --allow-non-loopback to bind externally"
                ));
            }
            Ok(addr.to_string())
        }
        Err(_) => {
            if !allow_non_loopback {
                return Err(format!(
                    "host '{cleaned}' is not a loopback IP (use 127.0.0.1, ::1, or localhost)"
                ));
            }
            Ok(cleaned.to_string())
        }
    }
}

/// Parse an HTTP/HTTPS URL into its components. Rejects whitespace, control characters,
/// non-http(s) schemes, empty hostnames, and invalid ports.
pub fn parse_upstream_url(url: &str) -> Result<ParsedUrl, String> {
    if url.bytes().any(|b| b == b'\r' || b == b'\n' || b == 0) {
        return Err("upstream URL must not contain control characters".to_string());
    }
    let cleaned = url.trim();
    if cleaned.is_empty() || cleaned.chars().any(|ch| ch.is_whitespace() || (ch as u32) < 32) {
        return Err("upstream URL must not be empty or contain whitespace".to_string());
    }
    let (raw_scheme, rest) = cleaned
        .split_once("://")
        .ok_or_else(|| "upstream URL must use http:// or https:// with a hostname".to_string())?;
    let scheme = raw_scheme.to_ascii_lowercase();
    if scheme != "http" && scheme != "https" {
        return Err("upstream URL must use http:// or https:// with a hostname".to_string());
    }

    // Strip #fragment first, then ?query, then /path.
    let without_frag = match rest.find('#') {
        Some(idx) => &rest[..idx],
        None => rest,
    };
    let (before_query, query) = match without_frag.find('?') {
        Some(idx) => (&without_frag[..idx], Some(without_frag[idx + 1..].to_string())),
        None => (without_frag, None),
    };
    let (authority, path) = match before_query.find('/') {
        Some(idx) => (&before_query[..idx], before_query[idx..].to_string()),
        None => (before_query, String::new()),
    };
    if authority.is_empty() {
        return Err("upstream URL must use http:// or https:// with a hostname".to_string());
    }

    // Strip optional userinfo@ using rfind so passwords containing '@' remain bounded.
    let hostport = match authority.rfind('@') {
        Some(idx) => &authority[idx + 1..],
        None => authority,
    };
    if hostport.is_empty() {
        return Err("upstream URL must use http:// or https:// with a hostname".to_string());
    }

    let (host, port) = if let Some(after_open) = hostport.strip_prefix('[') {
        let (ipv6_raw, rem) = after_open
            .split_once(']')
            .ok_or_else(|| "upstream URL has malformed IPv6 literal".to_string())?;
        if ipv6_raw.is_empty() || ipv6_raw.parse::<IpAddr>().is_err() {
            return Err("upstream URL has invalid IPv6 host".to_string());
        }
        let port = if rem.is_empty() {
            None
        } else if let Some(port_str) = rem.strip_prefix(':') {
            if port_str.is_empty() {
                None
            } else {
                let parsed = port_str
                    .parse::<u16>()
                    .map_err(|_| "upstream URL has invalid port".to_string())?;
                if parsed == 0 {
                    return Err("upstream URL port must be between 1 and 65535".to_string());
                }
                Some(parsed)
            }
        } else {
            return Err("upstream URL has trailing characters after IPv6 host".to_string());
        };
        (ipv6_raw.to_ascii_lowercase(), port)
    } else if let Some((h, port_str)) = hostport.rsplit_once(':') {
        if h.is_empty() || h.contains(':') {
            return Err("upstream URL has invalid hostname".to_string());
        }
        let port = if port_str.is_empty() {
            None
        } else {
            let parsed = port_str
                .parse::<u16>()
                .map_err(|_| "upstream URL has invalid port".to_string())?;
            if parsed == 0 {
                return Err("upstream URL port must be between 1 and 65535".to_string());
            }
            Some(parsed)
        };
        (h.to_ascii_lowercase(), port)
    } else {
        (hostport.to_ascii_lowercase(), None)
    };

    if host.is_empty()
        || host
            .bytes()
            .any(|b| matches!(b, b'[' | b']' | b'/' | b'\\' | b'?' | b'#' | b'@'))
    {
        return Err("upstream URL must use http:// or https:// with a hostname".to_string());
    }

    Ok(ParsedUrl {
        scheme,
        host,
        port,
        path,
        query,
    })
}

/// Validate an upstream URL and return its trimmed canonical string.
pub fn validate_upstream_url(url: &str) -> Result<String, String> {
    parse_upstream_url(url)?;
    Ok(url.trim().to_string())
}

/// Remove credentials, query values, and fragments from a URL before logging or errors.
pub fn redact_url(url: &str) -> String {
    match parse_upstream_url(url) {
        Ok(parsed) => parsed.redacted(),
        Err(_) => "<invalid-url>".to_string(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn validates_loopback_hosts_and_rejects_external_by_default() {
        assert_eq!(validate_bind_host("127.0.0.1", false).unwrap(), "127.0.0.1");
        assert_eq!(validate_bind_host("localhost", false).unwrap(), "127.0.0.1");
        assert_eq!(validate_bind_host("LOCALHOST", false).unwrap(), "127.0.0.1");
        assert_eq!(validate_bind_host("::1", false).unwrap(), "::1");
        for external in ["0.0.0.0", "::", "192.0.2.10", "example.com", "", " 127.0.0.1\n"] {
            assert!(
                validate_bind_host(external, false).is_err(),
                "expected error for {external:?}"
            );
        }
        assert_eq!(validate_bind_host("0.0.0.0", true).unwrap(), "0.0.0.0");
        assert_eq!(validate_bind_host("::", true).unwrap(), "::");
    }

    #[test]
    fn redacts_credentials_and_query_params() {
        let redacted = redact_url("https://user:secret@api.example.org/signal?token=abc123#frag");
        assert_eq!(redacted, "https://api.example.org/signal?<redacted>");
        assert!(!redacted.contains("secret"));
        assert!(!redacted.contains("abc123"));
        assert!(!redacted.contains("frag"));

        assert_eq!(
            redact_url("http://user:p@ss@127.0.0.1:9999/smard-ren?token=rensecret"),
            "http://127.0.0.1:9999/smard-ren?<redacted>"
        );
        assert_eq!(
            redact_url("http://[::1]:9102/energy"),
            "http://[::1]:9102/energy"
        );
        assert_eq!(redact_url("not a url"), "<invalid-url>");
    }

    #[test]
    fn rejects_invalid_upstream_urls() {
        for bad in [
            "",
            "   ",
            "ftp://127.0.0.1/x",
            "http:///nohost",
            "http://user:pass@/path",
            "http://127.0.0.1:0/a",
            "http://[::1]:0/a",
            "http://127.0.0.1:99999/a",
            "http://127.0.0.1/bad path",
            "http://127.0.0.1/bad\r\n",
            "http://[::1/bad",
        ] {
            assert!(
                validate_upstream_url(bad).is_err(),
                "expected error for {bad:?}"
            );
        }
    }
}
