use fluxibri_control::{FLEET_METHOD, STATUS_METHOD, call, mcp};
use serde_json::json;
use std::path::Path;
use std::process::ExitCode;
use std::time::Duration;

fn main() -> ExitCode {
    let mut args = std::env::args_os().skip(1);
    let (Some(mode), Some(socket)) = (args.next(), args.next()) else {
        eprintln!("Usage: fluxibri-control status|fleet|mcp SOCKET [FLUXIBRI_VERSION]");
        return ExitCode::from(2);
    };
    let socket = Path::new(&socket);
    match mode.to_str() {
        Some("status") => match call(
            socket,
            STATUS_METHOD,
            json!({}),
            Some(Duration::from_secs(5)),
        ) {
            Ok(status) => println!("{status}"),
            Err(error) => {
                eprintln!("{error}");
                return ExitCode::FAILURE;
            }
        },
        Some("fleet") => match call(
            socket,
            FLEET_METHOD,
            json!({}),
            Some(Duration::from_secs(20)),
        ) {
            Ok(status) => println!("{status}"),
            Err(error) => {
                eprintln!("{error}");
                return ExitCode::FAILURE;
            }
        },
        Some("mcp") => {
            let version = args.next().and_then(|value| value.into_string().ok());
            if let Err(error) = mcp::serve(
                socket,
                version.as_deref().unwrap_or(env!("CARGO_PKG_VERSION")),
            ) {
                eprintln!("{error}");
                return ExitCode::FAILURE;
            }
        }
        _ => return ExitCode::from(2),
    }
    ExitCode::SUCCESS
}
