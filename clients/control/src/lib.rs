//! Bounded NDJSON transport for the user-local Fluxibri session socket.

use serde_json::{Value, json};
use std::fmt;
use std::io::{self, BufRead, BufReader, Read, Write};
use std::os::unix::net::UnixStream;
use std::path::Path;
use std::time::Duration;

pub const STATUS_METHOD: &str = "workspace.status";
pub const QUEUE_METHOD: &str = "workspace.queue";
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
    let stream = UnixStream::connect(socket)?;
    stream.set_read_timeout(timeout)?;
    stream.set_write_timeout(Some(WRITE_TIMEOUT))?;
    write_frame(
        &stream,
        &json!({"id": 1, "method": method, "params": params}),
    )?;
    let mut reader = BufReader::new(stream);
    let mut frame = Vec::new();
    let limit = if matches!(method, "image.render" | "image.result") { 25 } else { 8 } * 1024 * 1024;
    while read_frame(&mut reader, &mut frame, limit)? {
        let mut reply: Value = serde_json::from_slice(&frame).map_err(io::Error::from)?;
        if reply["id"] != 1 {
            return Err(io::Error::other("Invalid reply from the session service.").into());
        }
        if method == "session.ask" && reply["event"] == "ask.output" {
            continue;
        }
        if reply["ok"] == true {
            return Ok((reply["result"].take(), reader.into_inner()));
        }
        if let Some(message) = reply["error"]["message"].as_str() {
            return Err(Error::Request {
                code: reply["error"]["code"].as_str().unwrap_or("").into(),
                message: message.into(),
            });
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
}
