use serde_json::{Value, json};
use std::ffi::{CStr, CString, c_void};
use std::os::unix::ffi::OsStrExt;
use std::path::{Path, PathBuf};
use std::ptr::NonNull;
use std::sync::OnceLock;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Duration;

pub type Result<T> = std::result::Result<T, String>;

pub fn default_socket() -> PathBuf {
    let config = std::env::current_exe()
        .ok()
        .and_then(|path| {
            let config = path.parent()?.parent()?.join("Resources/config.json");
            serde_json::from_slice::<Value>(&std::fs::read(config).ok()?).ok()
        })
        .unwrap_or_default();
    config["sessionSocket"]
        .as_str()
        .map(PathBuf::from)
        .unwrap_or_else(|| {
            PathBuf::from(std::env::var_os("HOME").unwrap_or_default())
                .join(".fluxibri/session.sock")
        })
}

pub fn call(
    socket: &Path,
    method: &str,
    params: Value,
    timeout: Option<Duration>,
) -> Result<Value> {
    fluxibri_control::call(socket, method, params, timeout).map_err(|error| error.to_string())
}

pub fn call_with_progress(
    socket: &Path,
    method: &str,
    params: Value,
    timeout: Option<Duration>,
    progress: &mut dyn FnMut(&str),
) -> Result<Value> {
    fluxibri_control::call_with_progress(socket, method, params, timeout, progress)
        .map_err(|error| error.to_string())
}

fn cancel_ask_params(session_id: Option<&str>, request_id: Option<&str>) -> Value {
    let mut params = serde_json::Map::new();
    if let Some(id) = session_id.map(str::trim).filter(|id| !id.is_empty()) {
        params.insert("session_id".into(), json!(id));
    }
    if let Some(req) = request_id.map(str::trim).filter(|req| !req.is_empty()) {
        params.insert("request_id".into(), json!(req));
    }
    Value::Object(params)
}

pub fn cancel_ask(
    socket: &Path,
    session_id: Option<&str>,
    request_id: Option<&str>,
) -> Result<Value> {
    call(
        socket,
        "session.ask.cancel",
        cancel_ask_params(session_id, request_id),
        Some(Duration::from_secs(5)),
    )
}

pub fn edgeever_status(socket: &Path) -> Result<Value> {
    call(
        socket,
        "workspace.edgeever.status",
        json!({}),
        Some(Duration::from_secs(5)),
    )
}

fn edgeever_resolve_params(url: &str, memo_id: &str) -> Value {
    let mut params = serde_json::Map::new();
    let memo = memo_id.trim();
    let link = url.trim();
    if !memo.is_empty() {
        params.insert("memo_id".into(), json!(memo));
    }
    if !link.is_empty() {
        params.insert("url".into(), json!(link));
    }
    Value::Object(params)
}

pub fn edgeever_resolve(socket: &Path, url: &str, memo_id: &str) -> Result<Value> {
    call(
        socket,
        "workspace.edgeever.resolve",
        edgeever_resolve_params(url, memo_id),
        Some(Duration::from_secs(120)),
    )
}

pub fn workspace_status(socket: &Path) -> Result<Value> {
    let timeout = Some(Duration::from_secs(5));
    match fluxibri_control::call(
        socket,
        fluxibri_control::STATUS_METHOD,
        json!({"include_system": true}),
        timeout,
    ) {
        Err(error) if error.is_method_missing() => call(socket, "status.get", json!({}), timeout),
        result => result.map_err(|error| error.to_string()),
    }
}

#[derive(Debug)]
pub enum VoiceEvent {
    Local(String),
    Input(String),
    ManualCapture(bool),
    Stage(String),
    Level(f64),
    Conversation(String),
    Transcript(String),
    Reply(String),
    SpeechVoice(SpeechVoice),
    Activity(Value),
    Sources(Value),
    Notice(String),
    Finished(Option<String>),
}

#[derive(Debug, PartialEq, Eq)]
pub struct SpeechVoice {
    pub model: String,
    tier: &'static str,
    label: &'static str,
}

impl SpeechVoice {
    fn tier_meta(tier: &str) -> Option<(&'static str, &'static str)> {
        match tier {
            "economy" => Some(("economy", "Economy voice")),
            "quality" => Some(("quality", "Quality voice")),
            "standard" => Some(("standard", "Standard voice")),
            _ => None,
        }
    }

    pub fn from_status(status: &Value) -> Option<Self> {
        let voice = &status["tts_voice"];
        let (tier, label) = Self::tier_meta(voice["tier"].as_str()?)?;
        let model = voice["model"].as_str()?.trim();
        if model.is_empty() || model.len() > 80 || model.chars().any(char::is_control) {
            return None;
        }
        Some(Self {
            model: model.into(),
            tier,
            label,
        })
    }

    pub fn from_tts_activity(activity: &Value) -> Option<Self> {
        let (tier, label) = Self::tier_meta(activity["tier"].as_str()?)?;
        let model = activity["model"]
            .as_str()
            .map(str::trim)
            .filter(|m| m.len() <= 80 && !m.chars().any(char::is_control))
            .unwrap_or_default();
        Some(Self {
            model: model.into(),
            tier,
            label,
        })
    }

    pub fn tier(&self) -> &'static str {
        self.tier
    }

    pub fn label(&self) -> &'static str {
        self.label
    }
}

/// Declarative channel hardware/model metadata emitted by Powergate (`/channels` and
/// `models.inventory`). Optional fields are omitted gracefully when unset.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct ChannelMetadata {
    pub family: Option<String>,
    pub accelerator: Option<String>,
    pub size_class: Option<String>,
    pub context_window: Option<u64>,
    pub draw_w: Option<f64>,
    pub on_demand: bool,
    pub backend_running: Option<bool>,
}

impl ChannelMetadata {
    fn clean_tag(value: &Value, max_len: usize) -> Option<String> {
        let trimmed = value.as_str()?.trim();
        if trimmed.is_empty() || trimmed.len() > max_len || trimmed.chars().any(char::is_control) {
            return None;
        }
        Some(trimmed.to_owned())
    }

    pub fn from_value(channel: &Value) -> Self {
        Self {
            family: Self::clean_tag(&channel["family"], 32),
            accelerator: Self::clean_tag(&channel["accelerator"], 16),
            size_class: Self::clean_tag(&channel["size_class"], 16),
            context_window: channel["context_window"].as_u64().filter(|c| *c > 0),
            draw_w: channel["draw_w"]
                .as_f64()
                .filter(|w| w.is_finite() && *w >= 0.0),
            on_demand: channel["on_demand"] == true,
            backend_running: channel["backend_running"].as_bool(),
        }
    }

    pub fn has_declarative_tags(&self) -> bool {
        self.family.is_some() || self.accelerator.is_some() || self.size_class.is_some()
    }

    pub fn format_context_window(tokens: u64) -> String {
        if tokens >= 1024 && tokens.is_multiple_of(1024) {
            format!("{}K", tokens / 1024)
        } else if tokens >= 1000 && tokens.is_multiple_of(1000) {
            format!("{}K", tokens / 1000)
        } else {
            format!("{tokens}")
        }
    }

    /// Clean single-line declarative subtitle (e.g. `family-a · gpu · medium · 16K`),
    /// omitting unset fields and returning `None` when no declarative tags are set.
    pub fn badge_line(&self) -> Option<String> {
        if !self.has_declarative_tags() {
            return None;
        }
        let mut parts = Vec::with_capacity(4);
        if let Some(family) = &self.family {
            parts.push(family.clone());
        }
        if let Some(accel) = &self.accelerator {
            parts.push(accel.clone());
        }
        if let Some(size) = &self.size_class {
            parts.push(size.clone());
        }
        if let Some(ctx) = self.context_window {
            parts.push(Self::format_context_window(ctx));
        }
        Some(parts.join(" · "))
    }
}

/// Powergate `/power["burst"]` verdict, parsed strictly fail-closed.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct BurstState {
    pub allowed: bool,
    pub min_surplus_w: Option<f64>,
}

impl BurstState {
    pub fn from_power(power: &Value) -> Option<Self> {
        let burst = power.get("burst")?.as_object()?;
        let allowed = burst.get("allowed")?.as_bool()?;
        let min_surplus_w = burst
            .get("min_surplus_w")
            .and_then(Value::as_f64)
            .filter(|v| v.is_finite() && *v >= 0.0);
        Some(Self {
            allowed,
            min_surplus_w,
        })
    }
}

type EventCallback = unsafe extern "C" fn(*const c_void, i32, *const u8, usize);
type AudioRun =
    unsafe extern "C" fn(NonNull<c_void>, *const u8, usize, *const c_void, EventCallback);
type AudioAction = unsafe extern "C" fn(NonNull<c_void>);
type AudioSetMuted = unsafe extern "C" fn(NonNull<c_void>, bool) -> bool;
type AudioInputs = unsafe extern "C" fn(*mut c_void, EventCallback);

struct AudioApi {
    allowed: unsafe extern "C" fn() -> bool,
    create: unsafe extern "C" fn() -> NonNull<c_void>,
    stop: AudioAction,
    toggle_capture: AudioAction,
    set_muted: AudioSetMuted,
    inputs: AudioInputs,
    release: AudioAction,
    run: AudioRun,
}

impl AudioApi {
    fn bundled() -> Result<&'static Self> {
        static AUDIO_API: OnceLock<Result<AudioApi>> = OnceLock::new();
        AUDIO_API
            .get_or_init(Self::load)
            .as_ref()
            .map_err(Clone::clone)
    }

    fn load() -> Result<Self> {
        let symbol = native_symbol;
        // These signatures are the C ABI exported by VoiceAudio.swift.
        unsafe {
            Ok(Self {
                allowed: std::mem::transmute::<*mut c_void, unsafe extern "C" fn() -> bool>(
                    symbol(c"fluxibri_microphone_allowed")?,
                ),
                create: std::mem::transmute::<*mut c_void, unsafe extern "C" fn() -> NonNull<c_void>>(
                    symbol(c"fluxibri_audio_create")?,
                ),
                stop: std::mem::transmute::<*mut c_void, AudioAction>(symbol(
                    c"fluxibri_audio_stop",
                )?),
                toggle_capture: std::mem::transmute::<*mut c_void, AudioAction>(symbol(
                    c"fluxibri_audio_toggle_capture",
                )?),
                set_muted: std::mem::transmute::<*mut c_void, AudioSetMuted>(symbol(
                    c"fluxibri_audio_set_muted",
                )?),
                inputs: std::mem::transmute::<*mut c_void, AudioInputs>(symbol(
                    c"fluxibri_audio_inputs",
                )?),
                release: std::mem::transmute::<*mut c_void, AudioAction>(symbol(
                    c"fluxibri_audio_release",
                )?),
                run: std::mem::transmute::<*mut c_void, AudioRun>(symbol(c"fluxibri_audio_run")?),
            })
        }
    }
}

pub fn native_symbol(name: &CStr) -> Result<*mut c_void> {
    static LIBRARY: OnceLock<Result<usize>> = OnceLock::new();
    let handle = *LIBRARY
        .get_or_init(|| {
            let executable = std::env::current_exe().map_err(|error| error.to_string())?;
            let path = executable
                .parent()
                .and_then(Path::parent)
                .ok_or("Could not locate the Fluxibri media library.")?
                .join("Frameworks/libFluxibriAudio.dylib");
            let path =
                CString::new(path.as_os_str().as_bytes()).map_err(|error| error.to_string())?;
            // Swift metadata and media callbacks can live until app exit.
            NonNull::new(unsafe { libc::dlopen(path.as_ptr(), libc::RTLD_LOCAL | libc::RTLD_NOW) })
                .map(|handle| handle.as_ptr() as usize)
                .ok_or_else(loader_error)
        })
        .as_ref()
        .map_err(Clone::clone)?;
    NonNull::new(unsafe { libc::dlsym(handle as *mut c_void, name.as_ptr()) })
        .map(NonNull::as_ptr)
        .ok_or_else(loader_error)
}

pub fn audio_inputs() -> Result<Vec<String>> {
    unsafe extern "C" fn collect(context: *const c_void, _: i32, name: *const u8, len: usize) {
        if len == 0 {
            return;
        }
        // The bridge calls back synchronously and the name lives for this call.
        let names = unsafe { &mut *context.cast_mut().cast::<Vec<String>>() };
        let bytes = unsafe { std::slice::from_raw_parts(name, len) };
        let name = String::from_utf8_lossy(bytes).into_owned();
        if !names.contains(&name) {
            names.push(name);
        }
    }
    let mut names: Vec<String> = Vec::new();
    let api = AudioApi::bundled()?;
    unsafe { (api.inputs)((&mut names as *mut Vec<String>).cast(), collect) };
    Ok(names)
}

fn loader_error() -> String {
    let error = unsafe { libc::dlerror() };
    if error.is_null() {
        "Could not load the Fluxibri audio library.".into()
    } else {
        unsafe { CStr::from_ptr(error) }
            .to_string_lossy()
            .into_owned()
    }
}

struct AudioEngine {
    api: &'static AudioApi,
    handle: NonNull<c_void>,
}

// Swift synchronizes stop with its single audio worker and drains all
// callbacks before run returns. Only the last Voice owner releases it.
unsafe impl Send for AudioEngine {}
unsafe impl Sync for AudioEngine {}

impl Drop for AudioEngine {
    fn drop(&mut self) {
        unsafe { (self.api.release)(self.handle) }
    }
}

pub struct Voice {
    audio: OnceLock<AudioEngine>,
    stopped: AtomicBool,
}

type VoiceSink<'a> = dyn Fn(VoiceEvent) + Sync + 'a;

struct VoiceCallback<'a> {
    sink: &'a VoiceSink<'a>,
    error: std::sync::Mutex<Option<String>>,
}

unsafe extern "C" fn audio_event(context: *const c_void, kind: i32, text: *const u8, len: usize) {
    // Bridge contract: context is retained by run and the UTF-8 bytes are
    // valid for this call. Copy the text before sending it to the UI thread.
    let callback = unsafe { &*context.cast::<VoiceCallback<'_>>() };
    let bytes = if len == 0 {
        &[]
    } else {
        unsafe { std::slice::from_raw_parts(text, len) }
    };
    let text = String::from_utf8_lossy(bytes).into_owned();
    let event = match kind {
        0 => VoiceEvent::Local(text),
        1 => VoiceEvent::Stage(text),
        2 => VoiceEvent::Level(text.parse::<f64>().unwrap_or_default().clamp(0.0, 1.0)),
        3 => VoiceEvent::Transcript(text),
        4 => VoiceEvent::Reply(text),
        5 => VoiceEvent::Notice(text),
        7 => VoiceEvent::Input(text),
        8 => VoiceEvent::ManualCapture(text == "1"),
        9 => match serde_json::from_str::<Value>(&text) {
            Ok(value) if value["sources"].is_array() => VoiceEvent::Sources(value),
            _ => return,
        },
        10 => match serde_json::from_str(&text)
            .ok()
            .as_ref()
            .and_then(SpeechVoice::from_status)
        {
            Some(voice) => VoiceEvent::SpeechVoice(voice),
            None => return,
        },
        11 => match serde_json::from_str::<Value>(&text) {
            Ok(value) if value.is_object() => VoiceEvent::Activity(value),
            _ => return,
        },
        6 => {
            *callback.error.lock().unwrap() = Some(text);
            return;
        }
        _ => return,
    };
    (callback.sink)(event);
}

impl Voice {
    pub fn new() -> Self {
        Self {
            audio: OnceLock::new(),
            stopped: AtomicBool::new(false),
        }
    }

    pub fn stop(&self) {
        self.stopped.store(true, Ordering::Release);
        if let Some(engine) = self.audio.get() {
            unsafe { (engine.api.stop)(engine.handle) }
        }
    }

    pub fn is_stopping(&self) -> bool {
        self.stopped.load(Ordering::Acquire)
    }

    pub fn toggle_capture(&self) {
        if !self.is_stopping()
            && let Some(engine) = self.audio.get()
        {
            unsafe { (engine.api.toggle_capture)(engine.handle) };
        }
    }

    pub fn set_muted(&self, muted: bool) -> bool {
        !self.is_stopping()
            && self
                .audio
                .get()
                .is_some_and(|engine| unsafe { (engine.api.set_muted)(engine.handle, muted) })
    }

    pub fn run(
        &self,
        socket: &Path,
        input: Option<&str>,
        context: Option<&str>,
        sink: &VoiceSink<'_>,
    ) {
        let result = self.run_managed(socket, input, context, sink);
        sink(VoiceEvent::Finished(if self.is_stopping() {
            None
        } else {
            result.err()
        }));
    }

    fn run_managed(
        &self,
        socket: &Path,
        input: Option<&str>,
        context: Option<&str>,
        sink: &VoiceSink<'_>,
    ) -> Result<()> {
        if self.is_stopping() {
            return Ok(());
        }
        let api = AudioApi::bundled()?;
        let engine = self.audio.get_or_init(|| AudioEngine {
            api,
            handle: unsafe { (api.create)() },
        });
        if self.is_stopping() {
            return Ok(());
        }
        if !unsafe { (api.allowed)() } {
            return Err(
                "Allow Fluxibri to use the microphone in System Settings → Privacy & Security."
                    .into(),
            );
        }
        if self.is_stopping() {
            return Ok(());
        }
        sink(VoiceEvent::Local("connecting".into()));
        let wait = Some(Duration::from_secs(45));
        let mut create = match input {
            Some(name) => json!({"kind": "voice", "overrides": {"audio.input": name}}),
            None => json!({"kind": "voice"}),
        };
        if let Some(id) = context {
            create["context_session"] = json!(id);
        }
        let created = call(socket, "session.create", create, wait)?;
        let id = created["id"]
            .as_str()
            .ok_or("The session service did not return a voice session.")?;
        let params = json!({"session_id": id});
        let run = || -> Result<()> {
            if self.is_stopping() {
                return Ok(());
            }
            let session = call(socket, "session.start", params.clone(), wait)?;
            if session["lifecycle"] != "active" {
                return Err(failure(&session["failure"]));
            }
            if self.is_stopping() {
                return Ok(());
            }
            let (_, lease) =
                fluxibri_control::connect(socket, "session.attach", params.clone(), wait)
                    .map_err(|error| error.to_string())?;
            sink(VoiceEvent::Conversation(id.into()));
            let bytes = serde_json::to_vec(&session).map_err(|error| error.to_string())?;
            let callback = VoiceCallback {
                sink,
                error: std::sync::Mutex::new(None),
            };
            unsafe {
                (engine.api.run)(
                    engine.handle,
                    bytes.as_ptr(),
                    bytes.len(),
                    (&callback as *const VoiceCallback<'_>).cast(),
                    audio_event,
                );
            }
            if let Some(error) = callback.error.into_inner().unwrap() {
                return Err(error);
            }
            if !self.is_stopping() {
                let final_state = call(socket, "session.get", params.clone(), wait)?;
                if final_state["failure"].is_object() {
                    return Err(failure(&final_state["failure"]));
                }
            }
            drop(lease);
            Ok(())
        };
        let outcome = run();
        let closed = call(socket, "session.end", params, wait)
            .map(|_| ())
            .map_err(|error| format!("Could not confirm the end of the voice session. {error}"));
        outcome.and(closed)
    }
}

fn failure(value: &Value) -> String {
    [
        value["message"]
            .as_str()
            .unwrap_or("Could not start a voice conversation."),
        value["hint"].as_str().unwrap_or(""),
    ]
    .into_iter()
    .filter(|part| !part.is_empty())
    .collect::<Vec<_>>()
    .join("\n")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn channel_metadata_formats_declarative_tags_and_omits_unset_fields() {
        let full_gpu = ChannelMetadata::from_value(&json!({
            "family": "family-a",
            "accelerator": "gpu",
            "size_class": "medium",
            "context_window": 16384,
            "draw_w": 75.0,
            "on_demand": true,
            "backend_running": true
        }));
        assert_eq!(
            full_gpu.badge_line().as_deref(),
            Some("family-a · gpu · medium · 16K")
        );
        assert_eq!(full_gpu.draw_w, Some(75.0));
        assert!(full_gpu.on_demand);
        assert_eq!(full_gpu.backend_running, Some(true));

        let apple_large = ChannelMetadata::from_value(&json!({
            "family": "family-b",
            "accelerator": "apple",
            "size_class": "large",
            "context_window": 8192
        }));
        assert_eq!(
            apple_large.badge_line().as_deref(),
            Some("family-b · apple · large · 8K")
        );

        let npu_partial = ChannelMetadata::from_value(&json!({
            "family": "family-a",
            "accelerator": "npu",
            "context_window": 16384
        }));
        assert_eq!(
            npu_partial.badge_line().as_deref(),
            Some("family-a · npu · 16K")
        );

        let legacy_only_ctx = ChannelMetadata::from_value(&json!({
            "context_window": 32768,
            "draw_w": 18.0
        }));
        assert_eq!(legacy_only_ctx.badge_line(), None);
        assert_eq!(legacy_only_ctx.context_window, Some(32768));

        let invalid = ChannelMetadata::from_value(&json!({
            "family": "bad\nline",
            "accelerator": "   ",
            "size_class": 42,
            "context_window": 0,
            "draw_w": -5.0
        }));
        assert_eq!(invalid.badge_line(), None);
        assert_eq!(invalid.context_window, None);
        assert_eq!(invalid.draw_w, None);
    }

    #[test]
    fn burst_state_parses_powergate_verdict_fail_closed() {
        let ready = BurstState::from_power(&json!({
            "burst": {"allowed": true, "min_surplus_w": 500.0}
        }))
        .unwrap();
        assert!(ready.allowed);
        assert_eq!(ready.min_surplus_w, Some(500.0));

        let blocked = BurstState::from_power(&json!({
            "burst": {"allowed": false, "min_surplus_w": 500.0}
        }))
        .unwrap();
        assert!(!blocked.allowed);

        assert_eq!(BurstState::from_power(&json!({})), None);
        assert_eq!(
            BurstState::from_power(&json!({"burst": {"allowed": "yes"}})),
            None
        );
    }

    #[test]
    fn rpc_param_builders_omit_empty_optional_fields() {
        assert_eq!(cancel_ask_params(None, None), json!({}));
        assert_eq!(cancel_ask_params(Some("  "), Some("")), json!({}));
        assert_eq!(
            cancel_ask_params(Some("s_0123456789ab"), Some("ask_1_2")),
            json!({"session_id": "s_0123456789ab", "request_id": "ask_1_2"})
        );
        assert_eq!(edgeever_resolve_params("", ""), json!({}));
        assert_eq!(
            edgeever_resolve_params("http://127.0.0.1:3000/memos/m1", " m1 "),
            json!({"memo_id": "m1", "url": "http://127.0.0.1:3000/memos/m1"})
        );
    }
}
