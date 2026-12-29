use crate::session;
use serde_json::{Value, json};
use std::ffi::c_void;
use std::path::{Path, PathBuf};
use std::sync::Mutex;
use std::sync::atomic::{AtomicBool, Ordering};

pub type ResolveCallback = extern "C" fn(*const u8, usize, *const u8, usize);

type WorkspaceOpenFn = unsafe extern "C" fn(
    *const u8,
    usize,
    *const u8,
    usize,
    *const u8,
    usize,
    bool,
    Option<ResolveCallback>,
);
type WorkspaceStatusFn = unsafe extern "C" fn(*const u8, usize, bool);
type WorkspaceAppearanceFn = unsafe extern "C" fn(i32);
type WorkspaceCloseFn = unsafe extern "C" fn();

static ACTIVE_SOCKET: Mutex<Option<PathBuf>> = Mutex::new(None);
static RESOLVING: AtomicBool = AtomicBool::new(false);

struct ResolveGuard;

impl Drop for ResolveGuard {
    fn drop(&mut self) {
        RESOLVING.store(false, Ordering::Release);
    }
}

pub fn set_socket(socket: &Path) {
    if let Ok(mut slot) = ACTIVE_SOCKET.lock() {
        *slot = Some(socket.to_path_buf());
    }
}

fn active_socket() -> PathBuf {
    ACTIVE_SOCKET
        .lock()
        .ok()
        .and_then(|slot| slot.clone())
        .unwrap_or_else(session::default_socket)
}

pub fn open(socket: &Path, url: &str, memo_id: &str, status: &str, reachable: bool) {
    set_socket(socket);
    if let Ok(ptr) = session::native_symbol(c"fluxibri_workspace_open") {
        let func: WorkspaceOpenFn =
            unsafe { std::mem::transmute::<*mut c_void, WorkspaceOpenFn>(ptr) };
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

pub fn check_status(socket: &Path) -> Value {
    set_socket(socket);
    session::edgeever_status(socket).unwrap_or_else(|err| {
        json!({
            "configured": false,
            "reachable": false,
            "url": "",
            "error": err,
        })
    })
}

pub fn resolve_note(socket: &Path, url: String, memo_id: String) -> Result<Value, String> {
    session::edgeever_resolve(socket, &url, &memo_id)
}

extern "C" fn on_resolve_clicked(
    url_ptr: *const u8,
    url_len: usize,
    memo_ptr: *const u8,
    memo_len: usize,
) {
    if RESOLVING
        .compare_exchange(false, true, Ordering::AcqRel, Ordering::Acquire)
        .is_err()
    {
        return;
    }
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
    let socket = active_socket();
    std::thread::spawn(move || {
        let _guard = ResolveGuard;
        match resolve_note(&socket, url, memo) {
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
        }
    });
}
