//! Read-only MCP tools over stdio. The session owner supplies all status data.

use crate::{DESKTOP_METHOD, QUEUE_METHOD, STATUS_METHOD, call, read_frame, write_frame};
use serde_json::{Value, json};
use std::io::{self, Write};
use std::path::Path;
use std::time::Duration;

const MODERN: &str = "2026-07-28";
const LEGACY: [&str; 3] = ["2025-11-25", "2025-06-18", "2024-11-05"];
const VERSION_KEY: &str = "io.modelcontextprotocol/protocolVersion";
const TOOL_TIMEOUT: Duration = Duration::from_secs(3);
const ARTIFACT_LIMIT: usize = 4 * 1024 * 1024;

const TOOLS: [(&str, &str, &str); 3] = [
    (
        "fluxibri_queue",
        "Read the scheduler state and task counts.",
        QUEUE_METHOD,
    ),
    (
        "fluxibri_status",
        "Read local power, vision, text and voice availability.",
        STATUS_METHOD,
    ),
    (
        "fluxibri_desktop_status",
        "Read the optional DeskDive desktop bridge status through Fluxibri.",
        DESKTOP_METHOD,
    ),
];

fn error(id: &Value, code: i64, message: &str) -> Value {
    json!({"jsonrpc": "2.0", "id": id, "error": {"code": code, "message": message}})
}

fn tools() -> Vec<Value> {
    let mut tools: Vec<Value> = TOOLS
        .iter()
        .map(|(name, description, _)| {
            json!({
                "name": name, "description": description,
                "inputSchema": {"type": "object", "additionalProperties": false},
                "annotations": {"readOnlyHint": true, "openWorldHint": false},
            })
        })
        .collect();
    tools.push(json!({
        "name": "fluxibri_3d_status", "description": "Read a shared 3D task and its artifact links.",
        "inputSchema": {"type": "object", "properties": {"id": {"type": "string", "pattern": "^m3-[0-9a-f]{24}$"}},
                        "required": ["id"], "additionalProperties": false},
        "annotations": {"readOnlyHint": true, "openWorldHint": false}
    }));
    tools
}

fn is_task_id(id: &str) -> bool {
    id.strip_prefix("m3-").is_some_and(|tail| {
        tail.len() == 24
            && tail
                .bytes()
                .all(|c| c.is_ascii_digit() || (b'a'..=b'f').contains(&c))
    })
}

fn task_result(socket: &Path, id: &str, legacy: Option<&str>) -> Value {
    let Ok(data) = call(
        socket,
        "task.get",
        json!({"id": id, "shared_only": true}),
        Some(TOOL_TIMEOUT),
    ) else {
        return json!({"content": [{"type": "text", "text": "The shared 3D task is unavailable."}], "isError": true});
    };
    let mut content = vec![json!({"type": "text", "text": data.to_string()})];
    if let Some(artifacts) = data["artifacts"]
        .as_array()
        .filter(|_| legacy != Some("2024-11-05"))
    {
        for item in artifacts {
            if let Some(artifact) = item["id"].as_str().filter(|s| is_artifact(s)) {
                content.push(json!({"type":"resource_link", "uri":format!("fluxibri://3d/{id}/{artifact}"),
                                    "name":item["name"], "mimeType":item["mime"], "size":item["size"]}));
            }
        }
    }
    let mut result = json!({"content": content});
    if legacy != Some("2024-11-05") {
        result["structuredContent"] = data;
    }
    result
}

fn is_artifact(name: &str) -> bool {
    matches!(name, "source" | "model" | "preview")
}

fn read_artifact(socket: &Path, uri: &str) -> Option<Value> {
    let (id, artifact) = uri.strip_prefix("fluxibri://3d/")?.split_once('/')?;
    if !is_task_id(id) || !is_artifact(artifact) {
        return None;
    }
    let mut blob = String::new();
    let mut offset = 0;
    loop {
        let chunk = call(
            socket,
            "task.artifact",
            json!({"id": id, "artifact": artifact, "offset": offset,
                                                         "shared_only": true}),
            Some(TOOL_TIMEOUT),
        )
        .ok()?;
        let size = chunk["size"].as_u64()? as usize;
        let encoded = chunk["data"].as_str()?;
        if size > ARTIFACT_LIMIT || blob.len() + encoded.len() > size.div_ceil(3) * 4 {
            return None;
        }
        blob.push_str(encoded);
        match chunk["next_offset"].as_u64() {
            Some(next) if next > offset && next < size as u64 => offset = next,
            None if blob.len() == size.div_ceil(3) * 4 => {
                return Some(
                    json!({"contents": [{"uri": uri, "mimeType": chunk["mime"], "blob": blob}]}),
                );
            }
            _ => return None,
        }
    }
}

fn invoke(socket: &Path, method: &str, legacy: Option<&str>) -> Value {
    let response = call(socket, method, json!({}), Some(TOOL_TIMEOUT)).and_then(|mut data| {
        let value = if method == STATUS_METHOD {
            data["power"].take()
        } else {
            data
        };
        if value.is_object() {
            Ok(value)
        } else {
            Err(io::Error::other("Missing workspace summary.").into())
        }
    });
    match response {
        Ok(data) => {
            let mut result = json!({"content": [{"type": "text", "text": data.to_string()}]});
            if legacy != Some("2024-11-05") {
                result["structuredContent"] = data;
            }
            result
        }
        Err(error) => {
            let message = if error.is_method_missing() {
                "Update and restart the local Fluxibri session service."
            } else {
                "The local Fluxibri session service could not provide this summary."
            };
            json!({"content": [{"type": "text", "text": message}], "isError": true})
        }
    }
}

fn respond(
    socket: &Path,
    version: &str,
    message: &Value,
    legacy: &mut Option<&'static str>,
) -> Option<Value> {
    let Some(method) = message["method"]
        .as_str()
        .filter(|_| message["jsonrpc"] == "2.0")
    else {
        return Some(error(&Value::Null, -32600, "Invalid JSON-RPC request."));
    };
    let id = message.get("id")?;
    if !(id.is_string() || id.is_i64() || id.is_u64()) {
        return Some(error(&Value::Null, -32600, "Invalid JSON-RPC request ID."));
    }
    let params = &message["params"];
    if message.get("params").is_some() && !params.is_object() {
        return Some(error(id, -32602, "Expected an object for parameters."));
    }
    let server = json!({"name": "fluxibri", "version": version});
    let protocol = params["_meta"][VERSION_KEY].as_str();
    let modern = protocol == Some(MODERN);
    if method != "initialize" && (protocol.is_some() && !modern || !modern && legacy.is_none()) {
        if let Some(requested) = protocol {
            let mut reply = error(id, -32022, "Unsupported protocol version.");
            reply["error"]["data"] = json!({"supported": [MODERN], "requested": requested});
            return Some(reply);
        }
        if method != "ping" {
            return Some(error(
                id,
                -32002,
                "Initialize or supply the MCP protocol metadata.",
            ));
        }
    }
    let mut result = match method {
        "server/discover" if modern => json!({
            "supportedVersions": [MODERN, LEGACY[0], LEGACY[1], LEGACY[2]],
            "capabilities": {"tools": {}, "resources": {}},
            "_meta": {"io.modelcontextprotocol/serverInfo": server},
        }),
        "initialize" => {
            let Some(requested) = params["protocolVersion"].as_str() else {
                return Some(error(id, -32602, "Expected an MCP protocol version."));
            };
            let selected = LEGACY
                .iter()
                .copied()
                .find(|&v| v == requested)
                .unwrap_or(LEGACY[0]);
            *legacy = Some(selected);
            json!({"protocolVersion": selected, "capabilities": {"tools": {}, "resources": {}}, "serverInfo": server})
        }
        "ping" => json!({}),
        "tools/list" => json!({"tools": tools()}),
        "resources/list" => json!({"resources": []}),
        "resources/templates/list" => json!({"resourceTemplates": []}),
        "resources/read" => {
            let Some(result) = params["uri"]
                .as_str()
                .and_then(|uri| read_artifact(socket, uri))
            else {
                return Some(error(id, -32002, "The shared 3D artifact is unavailable."));
            };
            result
        }
        "tools/call" => {
            if params["name"] == "fluxibri_3d_status" {
                let Some(arguments) = params["arguments"].as_object().filter(|obj| obj.len() == 1)
                else {
                    return Some(error(id, -32602, "Supply one 3D task ID."));
                };
                let Some(task) = arguments
                    .get("id")
                    .and_then(Value::as_str)
                    .filter(|s| is_task_id(s))
                else {
                    return Some(error(id, -32602, "Supply a valid 3D task ID."));
                };
                task_result(socket, task, if modern { None } else { *legacy })
            } else {
                let Some((_, _, rpc)) = TOOLS.iter().find(|(name, _, _)| params["name"] == *name)
                else {
                    return Some(error(id, -32602, "Unknown Fluxibri tool."));
                };
                if let Some(arguments) = params.get("arguments")
                    && !arguments.as_object().is_some_and(|obj| obj.is_empty())
                {
                    return Some(error(id, -32602, "This tool accepts no arguments."));
                }
                invoke(socket, rpc, if modern { None } else { *legacy })
            }
        }
        _ => return Some(error(id, -32601, "Method not found.")),
    };
    if modern {
        result["resultType"] = json!("complete");
    }
    Some(json!({"jsonrpc": "2.0", "id": id, "result": result}))
}

pub fn serve(socket: &Path, version: &str) -> io::Result<()> {
    let mut reader = io::stdin().lock();
    let mut output = io::stdout().lock();
    let mut frame = Vec::new();
    let mut legacy = None;
    while read_frame(&mut reader, &mut frame, 64 * 1024)? {
        let response = match serde_json::from_slice(&frame) {
            Ok(message) => respond(socket, version, &message, &mut legacy),
            Err(_) => Some(error(&Value::Null, -32700, "Invalid JSON.")),
        };
        if let Some(response) = response {
            write_frame(&mut output, &response)?;
            output.flush()?;
        }
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn modern_and_legacy_discover_the_same_read_only_tools() {
        let socket = Path::new("unused.sock");
        let mut legacy = None;
        let modern = json!({"_meta": {VERSION_KEY: MODERN}});
        let discover =
            json!({"jsonrpc": "2.0", "id": 1, "method": "server/discover", "params": modern});
        let offered = respond(socket, "0.0.2", &discover, &mut legacy).unwrap();
        assert_eq!(offered["result"]["supportedVersions"][0], MODERN);

        let initialize = json!({"jsonrpc": "2.0", "id": 2, "method": "initialize",
                                "params": {"protocolVersion": "2025-06-18"}});
        let handshake = respond(socket, "0.0.2", &initialize, &mut legacy).unwrap();
        assert_eq!(handshake["result"]["protocolVersion"], "2025-06-18");
        for params in [json!({}), modern] {
            let list = json!({"jsonrpc": "2.0", "id": 3, "method": "tools/list", "params": params});
            let reply = respond(socket, "0.0.2", &list, &mut legacy).unwrap();
            let offered = reply["result"]["tools"].as_array().unwrap();
            assert_eq!(offered.len(), 4);
            assert!(
                offered
                    .iter()
                    .all(|tool| tool["annotations"]["readOnlyHint"] == true)
            );
        }
    }

    #[test]
    fn caller_cannot_select_an_internal_method_or_read_a_session() {
        let mut legacy = Some(LEGACY[0]);
        let socket = Path::new("unused.sock");
        for params in [
            json!({"name": "session.history"}),
            json!({"name": "fluxibri_status", "arguments": {"recent_sessions": 20}}),
        ] {
            let call = json!({"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": params});
            let reply = respond(socket, "0.0.2", &call, &mut legacy).unwrap();
            assert_eq!(reply["error"]["code"], -32602);
        }
    }
}
