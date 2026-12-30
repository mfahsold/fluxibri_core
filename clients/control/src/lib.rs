//! Bounded NDJSON transport for the user-local Fluxibri session socket.

use serde_json::{Value, json};
use std::fmt;
use std::io::{self, BufRead, BufReader, Read, Write};
use std::os::unix::net::UnixStream;
use std::path::Path;
use std::time::Duration;

pub const STATUS_METHOD: &str = "workspace.status";
pub const FLEET_METHOD: &str = "workspace.fleet";
pub const QUEUE_METHOD: &str = "workspace.queue";
pub const DESKTOP_METHOD: &str = "desktop.status";
pub const CAPSULE_GET_METHOD: &str = "capsule.get";
pub const MEMORY_FACTS_LIST_METHOD: &str = "memory.facts.list";
pub const MEMORY_FACTS_ADD_METHOD: &str = "memory.facts.add";
pub const MEMORY_FACTS_SEARCH_METHOD: &str = "memory.facts.search";
pub const MEMORY_FACTS_PIN_METHOD: &str = "memory.facts.pin";
pub const MEMORY_FORGET_METHOD: &str = "memory.forget";
pub const MEMORY_UNDO_METHOD: &str = "memory.undo";
pub const MEMORY_INSPECT_METHOD: &str = "memory.inspect";
pub const MEMORY_DREAM_RUN_METHOD: &str = "memory.dream.run";
pub const MEMORY_DREAM_ROLLBACK_METHOD: &str = "memory.dream.rollback";
const WRITE_TIMEOUT: Duration = Duration::from_secs(5);

#[derive(Debug)]
pub enum Error {
    Wire(io::Error),
    Request { code: String, message: String },
}

impl Error {
    pub fn is_method_missing(&self) -> bool {
        matches!(self, Self::Request { code, .. } if code == "method_not_found")
    }
}

impl From<io::Error> for Error {
    fn from(error: io::Error) -> Self {
        Self::Wire(error)
    }
}

impl fmt::Display for Error {
    fn fmt(&self, out: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::Wire(error) => error.fmt(out),
            Self::Request { message, .. } => out.write_str(message),
        }
    }
}

fn write_frame(mut output: impl Write, value: &Value) -> io::Result<()> {
    let mut bytes = serde_json::to_vec(value)?;
    bytes.push(b'\n');
    output.write_all(&bytes)
}

fn read_frame(reader: &mut impl BufRead, frame: &mut Vec<u8>, limit: u64) -> io::Result<bool> {
    frame.clear();
    if reader.take(limit).read_until(b'\n', frame)? == 0 {
        return Ok(false);
    }
    if frame.last() != Some(&b'\n') {
        return Err(io::Error::other("Incomplete or oversized JSON frame."));
    }
    Ok(true)
}

pub fn connect(
    socket: &Path,
    method: &str,
    params: Value,
    timeout: Option<Duration>,
) -> Result<(Value, UnixStream), Error> {
    connect_with_progress(socket, method, params, timeout, &mut |_| {})
}

pub fn connect_with_progress(
    socket: &Path,
    method: &str,
    params: Value,
    timeout: Option<Duration>,
    progress: &mut dyn FnMut(&str),
) -> Result<(Value, UnixStream), Error> {
    let stream = UnixStream::connect(socket)?;
    stream.set_read_timeout(timeout)?;
    stream.set_write_timeout(Some(WRITE_TIMEOUT))?;
    write_frame(
        &stream,
        &json!({"id": 1, "method": method, "params": params}),
    )?;
    let limit = if matches!(method, "image.render" | "image.result") {
        96
    } else {
        8
    } * 1024
        * 1024;
    let mut reader = BufReader::new(stream);
    let reply = read_reply_with_progress(&mut reader, method, limit, progress)?;
    Ok((reply, reader.into_inner()))
}

#[cfg(test)]
fn read_reply(reader: &mut impl BufRead, method: &str, limit: u64) -> Result<Value, Error> {
    read_reply_with_progress(reader, method, limit, &mut |_| {})
}

fn read_reply_with_progress(
    reader: &mut impl BufRead,
    method: &str,
    limit: u64,
    progress: &mut dyn FnMut(&str),
) -> Result<Value, Error> {
    let mut frame = Vec::new();
    while read_frame(reader, &mut frame, limit)? {
        let mut reply: Value = serde_json::from_slice(&frame).map_err(io::Error::from)?;
        if reply["id"] != 1 {
            return Err(io::Error::other("Invalid reply from the session service.").into());
        }
        if matches!(method, "session.ask" | "session.ask_memory") && reply["event"] == "ask.output"
        {
            if let Some(text) = reply["text"].as_str() {
                progress(text);
            }
            continue;
        }
        if method == "models.benchmark" && reply["event"] == "benchmark.progress" {
            let text = reply["text"].as_str().map(str::trim).unwrap_or("");
            let formatted = match (reply["done"].as_u64(), reply["total"].as_u64()) {
                (Some(done), Some(total)) if !text.is_empty() => {
                    let prefix = format!("[{done}/{total}]");
                    if text.starts_with(&prefix) {
                        text.to_owned()
                    } else {
                        format!("{prefix} {text}")
                    }
                }
                (Some(done), Some(total)) => format!("[{done}/{total}]"),
                _ => text.to_owned(),
            };
            if !formatted.is_empty() {
                progress(&formatted);
            }
            continue;
        }
        match reply["ok"].as_bool() {
            Some(true) => {
                if let Some(result) = reply.get_mut("result") {
                    return Ok(result.take());
                }
            }
            Some(false) => {
                if let Some(message) = reply["error"]["message"].as_str() {
                    return Err(Error::Request {
                        code: reply["error"]["code"].as_str().unwrap_or("").into(),
                        message: message.into(),
                    });
                }
            }
            None => {}
        }
        return Err(io::Error::other("Invalid reply from the session service.").into());
    }
    Err(io::Error::other("The session service closed the connection.").into())
}

pub fn call(
    socket: &Path,
    method: &str,
    params: Value,
    timeout: Option<Duration>,
) -> Result<Value, Error> {
    connect(socket, method, params, timeout).map(|(value, _)| value)
}

pub fn call_with_progress(
    socket: &Path,
    method: &str,
    params: Value,
    timeout: Option<Duration>,
    progress: &mut dyn FnMut(&str),
) -> Result<Value, Error> {
    connect_with_progress(socket, method, params, timeout, progress).map(|(value, _)| value)
}

pub fn capsule_get_params(scope: &str, include_private: bool, query: &str) -> Value {
    let mut params = serde_json::Map::new();
    let trimmed_scope = scope.trim();
    if !trimmed_scope.is_empty() {
        params.insert("scope".into(), json!(trimmed_scope));
    }
    params.insert("include_private".into(), json!(include_private));
    let trimmed_query = query.trim();
    if !trimmed_query.is_empty() {
        params.insert("query".into(), json!(trimmed_query));
    }
    Value::Object(params)
}

pub fn capsule_get(
    socket: &Path,
    scope: &str,
    include_private: bool,
    query: &str,
    timeout: Option<Duration>,
) -> Result<Value, Error> {
    call(
        socket,
        CAPSULE_GET_METHOD,
        capsule_get_params(scope, include_private, query),
        timeout,
    )
}

pub fn memory_facts_list_params(
    scope: Option<&str>,
    include_private: bool,
    include_retired: bool,
    limit: usize,
) -> Value {
    let mut params = serde_json::Map::new();
    if let Some(sc) = scope.map(str::trim).filter(|s| !s.is_empty()) {
        params.insert("scope".into(), json!(sc));
    }
    params.insert("include_private".into(), json!(include_private));
    params.insert("include_retired".into(), json!(include_retired));
    params.insert("limit".into(), json!(limit));
    Value::Object(params)
}

pub fn memory_facts_list(
    socket: &Path,
    scope: Option<&str>,
    include_private: bool,
    include_retired: bool,
    limit: usize,
    timeout: Option<Duration>,
) -> Result<Value, Error> {
    call(
        socket,
        MEMORY_FACTS_LIST_METHOD,
        memory_facts_list_params(scope, include_private, include_retired, limit),
        timeout,
    )
}

pub fn memory_facts_search(
    socket: &Path,
    query: &str,
    scope: &str,
    include_private: bool,
    k: usize,
    timeout: Option<Duration>,
) -> Result<Value, Error> {
    call(
        socket,
        MEMORY_FACTS_SEARCH_METHOD,
        json!({
            "query": query,
            "scope": scope,
            "include_private": include_private,
            "k": k,
        }),
        timeout,
    )
}

pub fn memory_facts_pin_params(fact_id: &str, pinned: bool) -> Value {
    json!({
        "fact_id": fact_id.trim(),
        "pinned": pinned,
    })
}

pub fn memory_facts_pin(
    socket: &Path,
    fact_id: &str,
    pinned: bool,
    timeout: Option<Duration>,
) -> Result<Value, Error> {
    call(
        socket,
        MEMORY_FACTS_PIN_METHOD,
        memory_facts_pin_params(fact_id, pinned),
        timeout,
    )
}

pub fn memory_forget_params(fact_id: &str, reason: &str, hard_delete: bool) -> Value {
    let mut params = serde_json::Map::new();
    params.insert("fact_id".into(), json!(fact_id.trim()));
    let clean_reason = reason.trim();
    if !clean_reason.is_empty() {
        params.insert("reason".into(), json!(clean_reason));
    }
    params.insert("hard_delete".into(), json!(hard_delete));
    Value::Object(params)
}

pub fn memory_forget(
    socket: &Path,
    fact_id: &str,
    reason: &str,
    hard_delete: bool,
    timeout: Option<Duration>,
) -> Result<Value, Error> {
    call(
        socket,
        MEMORY_FORGET_METHOD,
        memory_forget_params(fact_id, reason, hard_delete),
        timeout,
    )
}

pub fn memory_undo_params(event_id: Option<i64>) -> Value {
    match event_id {
        Some(id) if id > 0 => json!({"event_id": id}),
        _ => json!({}),
    }
}

pub fn memory_undo(
    socket: &Path,
    event_id: Option<i64>,
    timeout: Option<Duration>,
) -> Result<Value, Error> {
    call(
        socket,
        MEMORY_UNDO_METHOD,
        memory_undo_params(event_id),
        timeout,
    )
}

pub fn memory_inspect_params(
    fact_id: Option<&str>,
    scope: &str,
    include_private: bool,
) -> Value {
    let mut params = serde_json::Map::new();
    if let Some(id) = fact_id.map(str::trim).filter(|id| !id.is_empty()) {
        params.insert("fact_id".into(), json!(id));
    }
    let trimmed_scope = scope.trim();
    if !trimmed_scope.is_empty() {
        params.insert("scope".into(), json!(trimmed_scope));
    }
    params.insert("include_private".into(), json!(include_private));
    Value::Object(params)
}

pub fn memory_inspect(
    socket: &Path,
    fact_id: Option<&str>,
    scope: &str,
    include_private: bool,
    timeout: Option<Duration>,
) -> Result<Value, Error> {
    call(
        socket,
        MEMORY_INSPECT_METHOD,
        memory_inspect_params(fact_id, scope, include_private),
        timeout,
    )
}

pub mod mcp;

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn framing_preserves_multiple_lines_and_rejects_a_truncated_frame() {
        let mut input = &b"{}\n{}\nnot a complete line"[..];
        let mut frame = Vec::new();
        assert!(read_frame(&mut input, &mut frame, 4).unwrap());
        assert!(read_frame(&mut input, &mut frame, 4).unwrap());
        assert!(read_frame(&mut input, &mut frame, 4).is_err());
    }

    #[test]
    fn both_ask_methods_wait_for_the_final_reply() {
        let progress = "{\"id\":1,\"event\":\"ask.output\",\"text\":\"Reading\"}\n";
        let success = format!("{progress}{{\"id\":1,\"ok\":true,\"result\":null}}\n");
        let failure = format!(
            "{progress}{{\"id\":1,\"ok\":false,\"error\":{{\"code\":\"internal_error\",\"message\":\"Storage failed\"}}}}\n"
        );
        for method in ["session.ask", "session.ask_memory"] {
            assert_eq!(
                read_reply(&mut success.as_bytes(), method, 1024).unwrap(),
                Value::Null
            );
            assert!(matches!(read_reply(&mut failure.as_bytes(), method, 1024),
                Err(Error::Request { code, message }) if code == "internal_error" && message == "Storage failed"));
        }
    }

    #[test]
    fn progress_events_reach_the_callback_before_the_final_reply() {
        let input = "{not json}\n{\"id\":1,\"event\":\"ask.output\",\"text\":\"Reading\"}\n{\"id\":1,\"event\":\"ask.output\",\"text\":\"Thinking\"}\n{\"id\":1,\"ok\":true,\"result\":{\"exit_code\":0}}\n";
        let mut seen = Vec::new();
        let value = read_reply_with_progress(&mut input.as_bytes(), "session.ask", 1024, &mut |text| {
            seen.push(text.to_owned())
        });
        assert!(value.is_err(), "a malformed frame must still be rejected");

        let mut input = input.split_once('\n').unwrap().1.as_bytes();
        let mut seen = Vec::new();
        let value = read_reply_with_progress(&mut input, "session.ask", 1024, &mut |text| {
            seen.push(text.to_owned())
        })
        .unwrap();
        assert_eq!(seen, vec!["Reading", "Thinking"]);
        assert_eq!(value, json!({"exit_code": 0}));
    }

    #[test]
    fn progress_events_are_ignored_by_other_methods() {
        let mut input = "{\"id\":1,\"event\":\"ask.output\",\"text\":\"Reading\"}\n{\"id\":1,\"ok\":true,\"result\":1}\n".as_bytes();
        assert!(read_reply(&mut input, "session.get", 1024).is_err());

        let mut bench_event = "{\"id\":1,\"event\":\"benchmark.progress\",\"text\":\"Step 1\",\"done\":1,\"total\":3}\n{\"id\":1,\"ok\":true,\"result\":1}\n".as_bytes();
        assert!(read_reply(&mut bench_event, "session.ask", 1024).is_err());

        let mut ask_event = "{\"id\":1,\"event\":\"ask.output\",\"text\":\"Reading\"}\n{\"id\":1,\"ok\":true,\"result\":1}\n".as_bytes();
        assert!(read_reply(&mut ask_event, "models.benchmark", 1024).is_err());
    }

    #[test]
    fn benchmark_progress_streams_counts_and_text_before_final_reply() {
        let input = concat!(
            "{\"id\":1,\"event\":\"benchmark.progress\",\"text\":\"Starting quick suite\"}\n",
            "{\"id\":1,\"event\":\"benchmark.progress\",\"text\":\"Running route-a\",\"done\":1,\"total\":3}\n",
            "{\"id\":1,\"event\":\"benchmark.progress\",\"text\":\"[2/3] Running route-b\",\"done\":2,\"total\":3}\n",
            "{\"id\":1,\"event\":\"benchmark.progress\",\"done\":3,\"total\":3}\n",
            "{\"id\":1,\"event\":\"benchmark.progress\"}\n",
            "{\"id\":1,\"ok\":true,\"result\":{\"run_id\":\"b_01\",\"results\":[]}}\n"
        );
        let mut seen = Vec::new();
        let value = read_reply_with_progress(
            &mut input.as_bytes(),
            "models.benchmark",
            4096,
            &mut |text| seen.push(text.to_owned()),
        )
        .unwrap();
        assert_eq!(
            seen,
            vec![
                "Starting quick suite",
                "[1/3] Running route-a",
                "[2/3] Running route-b",
                "[3/3]",
            ]
        );
        assert_eq!(value, json!({"run_id": "b_01", "results": []}));
    }

    #[test]
    fn benchmark_progress_propagates_request_errors_after_progress_frames() {
        let input = concat!(
            "{\"id\":1,\"event\":\"benchmark.progress\",\"text\":\"Checking worker\",\"done\":0,\"total\":2}\n",
            "{\"id\":1,\"ok\":false,\"error\":{\"code\":\"busy\",\"message\":\"Active inference in progress\"}}\n"
        );
        let mut seen = Vec::new();
        let err = read_reply_with_progress(
            &mut input.as_bytes(),
            "models.benchmark",
            4096,
            &mut |text| seen.push(text.to_owned()),
        )
        .unwrap_err();
        assert_eq!(seen, vec!["[0/2] Checking worker"]);
        assert!(matches!(
            err,
            Error::Request { code, message } if code == "busy" && message == "Active inference in progress"
        ));
    }

    #[test]
    fn a_success_reply_requires_an_explicit_result() {
        let mut frame = &b"{\"id\":1,\"ok\":true}\n"[..];
        assert!(matches!(
            read_reply(&mut frame, "session.end", 1024),
            Err(Error::Wire(_))
        ));
    }

    #[test]
    fn memory_capsule_rpc_param_builders_are_deterministic() {
        assert_eq!(
            capsule_get_params("household", false, ""),
            json!({"scope": "household", "include_private": false})
        );
        assert_eq!(
            capsule_get_params("project:abc123def456", false, "solar"),
            json!({"scope": "project:abc123def456", "include_private": false, "query": "solar"})
        );
        assert_eq!(
            memory_facts_list_params(None, true, false, 100),
            json!({"include_private": true, "include_retired": false, "limit": 100})
        );
        assert_eq!(
            memory_facts_list_params(Some("household"), false, false, 50),
            json!({"scope": "household", "include_private": false, "include_retired": false, "limit": 50})
        );
        assert_eq!(
            memory_facts_pin_params(" f_0123456789abcdef ", true),
            json!({"fact_id": "f_0123456789abcdef", "pinned": true})
        );
        assert_eq!(
            memory_forget_params("f_0123456789abcdef", "", false),
            json!({"fact_id": "f_0123456789abcdef", "hard_delete": false})
        );
        assert_eq!(
            memory_forget_params("f_0123456789abcdef", "user request", true),
            json!({"fact_id": "f_0123456789abcdef", "reason": "user request", "hard_delete": true})
        );
        assert_eq!(memory_undo_params(None), json!({}));
        assert_eq!(memory_undo_params(Some(42)), json!({"event_id": 42}));
        assert_eq!(
            memory_inspect_params(Some("f_deadbeef00112233"), "household", false),
            json!({"fact_id": "f_deadbeef00112233", "scope": "household", "include_private": false})
        );
    }
}
