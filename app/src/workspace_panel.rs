use crate::session;
use serde_json::{Value, json};
use std::ffi::c_void;
use std::path::PathBuf;
use std::process::Command;

pub type ResolveCallback = extern "C" fn(*const u8, usize, *const u8, usize);

type WorkspaceOpenFn =
    unsafe extern "C" fn(*const u8, usize, *const u8, usize, *const u8, usize, bool, Option<ResolveCallback>);
type WorkspaceStatusFn = unsafe extern "C" fn(*const u8, usize, bool);
type WorkspaceAppearanceFn = unsafe extern "C" fn(i32);
type WorkspaceCloseFn = unsafe extern "C" fn();

pub fn open(url: &str, memo_id: &str, status: &str, reachable: bool) {
    if let Ok(ptr) = session::native_symbol(c"fluxibri_workspace_open") {
        let func: WorkspaceOpenFn = unsafe { std::mem::transmute::<*mut c_void, WorkspaceOpenFn>(ptr) };
        unsafe {
            func(
                url.as_ptr(),
                url.len(),
                memo_id.as_ptr(),
                memo_id.len(),
                status.as_ptr(),
                status.len(),
                reachable,
                Some(on_resolve_clicked),
            );
        }
    }
}

pub fn set_status(status: &str, reload: bool) {
    if let Ok(ptr) = session::native_symbol(c"fluxibri_workspace_set_status") {
        let func: WorkspaceStatusFn =
            unsafe { std::mem::transmute::<*mut c_void, WorkspaceStatusFn>(ptr) };
        unsafe {
            func(status.as_ptr(), status.len(), reload);
        }
    }
}

#[allow(dead_code)]
pub fn set_appearance(mode: i32) {
    if let Ok(ptr) = session::native_symbol(c"fluxibri_workspace_set_appearance") {
        let func: WorkspaceAppearanceFn =
            unsafe { std::mem::transmute::<*mut c_void, WorkspaceAppearanceFn>(ptr) };
        unsafe {
            func(mode);
        }
    }
}

pub fn close() {
    if let Ok(ptr) = session::native_symbol(c"fluxibri_workspace_close") {
        let func: WorkspaceCloseFn =
            unsafe { std::mem::transmute::<*mut c_void, WorkspaceCloseFn>(ptr) };
        unsafe {
            func();
        }
    }
}

fn find_repo_root() -> Option<PathBuf> {
    if let Ok(env_root) = std::env::var("FLUXIBRI_ROOT") {
        let candidate = PathBuf::from(env_root);
        if candidate.join("fluxibri/edgeever_bridge.py").is_file() {
            return Some(candidate);
        }
    }
    if let Ok(exe) = std::env::current_exe() {
        for ancestor in exe.ancestors() {
            if ancestor.join("fluxibri/edgeever_bridge.py").is_file() {
                return Some(ancestor.to_path_buf());
            }
        }
    }
    if let Ok(home) = std::env::var("HOME") {
        for rel in ["Projects/fluxibri_core", "fluxibri_core"] {
            let candidate = PathBuf::from(&home).join(rel);
            if candidate.join("fluxibri/edgeever_bridge.py").is_file() {
                return Some(candidate);
            }
        }
    }
    None
}

fn run_bridge(args: &[&str]) -> Result<Value, String> {
    let root = find_repo_root().ok_or_else(|| "Fluxibri repository not found.".to_owned())?;
    let output = Command::new("python3")
        .arg("-m")
        .arg("fluxibri.edgeever_bridge")
        .args(args)
        .current_dir(&root)
        .env("PYTHONPATH", &root)
        .output()
        .map_err(|err| format!("Could not run edgeever_bridge: {err}"))?;
    let stdout = String::from_utf8_lossy(&output.stdout).trim().to_owned();
    if stdout.is_empty() {
        let stderr = String::from_utf8_lossy(&output.stderr).trim().to_owned();
        return Err(if stderr.is_empty() {
            "EdgeEver bridge returned no output.".to_owned()
        } else {
            stderr
        });
    }
    serde_json::from_str::<Value>(&stdout)
        .map_err(|err| format!("Invalid EdgeEver bridge reply: {err}"))
}

pub fn check_status() -> Value {
    run_bridge(&["status"]).unwrap_or_else(|err| {
        json!({
            "configured": false,
            "reachable": false,
            "url": "",
            "error": err,
        })
    })
}

pub fn resolve_note(url: String, memo_id: String) -> Result<Value, String> {
    let mut args = vec!["resolve"];
    let memo_flag = memo_id.trim();
    let url_flag = url.trim();
    if !memo_flag.is_empty() {
        args.push("--memo");
        args.push(memo_flag);
    } else if !url_flag.is_empty() {
        args.push("--url");
        args.push(url_flag);
    }
    run_bridge(&args)
}

extern "C" fn on_resolve_clicked(
    url_ptr: *const u8,
    url_len: usize,
    memo_ptr: *const u8,
    memo_len: usize,
) {
    let url = if !url_ptr.is_null() && url_len > 0 {
        let bytes = unsafe { std::slice::from_raw_parts(url_ptr, url_len) };
        String::from_utf8_lossy(bytes).into_owned()
    } else {
        String::new()
    };
    let memo = if !memo_ptr.is_null() && memo_len > 0 {
        let bytes = unsafe { std::slice::from_raw_parts(memo_ptr, memo_len) };
        String::from_utf8_lossy(bytes).into_owned()
    } else {
        String::new()
    };
    std::thread::spawn(move || match resolve_note(url, memo) {
        Ok(reply) if reply["ok"] == true => {
            let handled = reply["handled"].as_u64().unwrap_or(0);
            let msg = if handled == 0 {
                "Done · no open @fluxibri comments".to_owned()
            } else {
                format!("Done · updated {handled} comment(s)")
            };
            set_status(&msg, handled > 0);
        }
        Ok(reply) => {
            let err = reply["error"].as_str().unwrap_or("Comments failed");
            set_status(&format!("Error: {err}"), false);
        }
        Err(err) => {
            set_status(&format!("Error: {err}"), false);
        }
    });
}
