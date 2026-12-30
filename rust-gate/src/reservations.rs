//! Atomic power reservations for model requests and the continuous voice lease.

use crate::circuits::Circuits;
use crate::config::{GateConfig, LOCAL_HOST_GROUP};
use crate::fleet::{
    quarter_watts, rejection_reason, score as worker_score, select, DispatchRequest, LatencyTracker, Worker,
};
use crate::policy::Policy;
use crate::routing::Route;
use crate::sampler::mono_now;
use std::collections::{HashMap, HashSet};
use std::fs::File;
use std::io::{self, Read};
use std::sync::Mutex;

#[derive(Clone, Debug, PartialEq)]
pub struct VoiceGrant {
    pub id: String,
    pub model: String,
    pub draw_w: f64,
    pub deadline: f64,
    pub hard_end: f64,
    pub host_group: String,
    pub adaptive_tts: bool,
    pub tts_tier: String,
    pub io_host_group: String,
}

impl VoiceGrant {
    pub fn seconds_left_at(&self, now: f64) -> u32 {
        (self.deadline - now).max(0.0).floor().min(u32::MAX as f64) as u32
    }

    pub fn seconds_left(&self) -> u32 {
        self.seconds_left_at(mono_now())
    }
}

#[derive(Clone, Debug)]
pub struct ActiveBackend {
    pub host_group: String,
    pub image: bool,
    pub draws: Vec<f64>,
}

#[derive(Default)]
struct ReservationState {
    active: HashMap<String, ActiveBackend>,
    voice: Option<VoiceGrant>,
    scores: HashMap<String, String>,
}

impl ReservationState {
    fn board_draw(&self) -> f64 {
        self.active
            .values()
            .map(|backend| {
                backend
                    .draws
                    .iter()
                    .copied()
                    .fold(f64::NEG_INFINITY, f64::max)
                    .max(0.0)
            })
            .sum()
    }

    fn image_busy(&self, host_group: &str) -> bool {
        self.active
            .values()
            .any(|backend| backend.image && backend.host_group == host_group)
    }

    fn live_voice_at(&mut self, now: f64) -> bool {
        if self
            .voice
            .as_ref()
            .is_some_and(|voice| voice.deadline <= now)
        {
            self.voice = None;
        }
        self.voice.is_some()
    }
}

fn token_urlsafe_from_path(path: &str, bytes: usize) -> io::Result<String> {
    let mut buffer = vec![0u8; bytes];
    File::open(path)?.read_exact(&mut buffer)?;
    const ALPHABET: &[u8] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";
    let mut output = String::new();
    for chunk in buffer.chunks(3) {
        let b0 = chunk[0] as u32;
        let b1 = chunk.get(1).copied().unwrap_or(0) as u32;
        let b2 = chunk.get(2).copied().unwrap_or(0) as u32;
        let joined = (b0 << 16) | (b1 << 8) | b2;
        output.push(ALPHABET[((joined >> 18) & 63) as usize] as char);
        output.push(ALPHABET[((joined >> 12) & 63) as usize] as char);
        if chunk.len() > 1 {
            output.push(ALPHABET[((joined >> 6) & 63) as usize] as char);
        }
        if chunk.len() > 2 {
            output.push(ALPHABET[(joined & 63) as usize] as char);
        }
    }
    Ok(output)
}

fn token_urlsafe(bytes: usize) -> io::Result<String> {
    token_urlsafe_from_path("/dev/urandom", bytes)
}

pub struct Reservations {
    state: Mutex<ReservationState>,
}

impl Default for Reservations {
    fn default() -> Self {
        Reservations {
            state: Mutex::new(ReservationState::default()),
        }
    }
}

impl Reservations {
    pub fn new() -> Self {
        Self::default()
    }

    fn voice_status_at(
        &self,
        draw_w: f64,
        available_w: f64,
        host_group: &str,
        now: f64,
    ) -> (bool, bool, bool) {
        let mut state = self.state.lock().unwrap();
        let busy = state.live_voice_at(now);
        let fits = state.board_draw() + draw_w <= available_w;
        let image_busy = state.image_busy(host_group);
        (busy, fits, image_busy)
    }

    pub fn voice_status(
        &self,
        draw_w: f64,
        available_w: f64,
        host_group: &str,
    ) -> (bool, bool, bool) {
        self.voice_status_at(draw_w, available_w, host_group, mono_now())
    }

    fn voice_allocation(
        state: &ReservationState,
        policy: &Policy,
        available_w: Option<f64>,
        adaptive_tts: bool,
    ) -> Option<(String, f64)> {
        let remaining = available_w.map(|available| available - state.board_draw());
        policy.voice_allocation(remaining, adaptive_tts)
    }

    #[allow(clippy::too_many_arguments)]
    fn start_voice_at(
        &self,
        model: &str,
        seconds: u32,
        policy: &Policy,
        available_w: Option<f64>,
        host_group: &str,
        adaptive_tts: bool,
        io_host_group: &str,
        now: f64,
    ) -> (Option<VoiceGrant>, Option<&'static str>) {
        let mut state = self.state.lock().unwrap();
        if state.live_voice_at(now) {
            return (None, Some("busy"));
        }
        if state.image_busy(host_group) {
            return (None, Some("image"));
        }
        let Some((tier, draw_w)) =
            Self::voice_allocation(&state, policy, available_w, adaptive_tts)
        else {
            return (None, Some("power"));
        };
        let Ok(grant_id) = token_urlsafe(16) else {
            return (None, Some("entropy"));
        };
        let end = now + f64::from(seconds);
        let grant = VoiceGrant {
            id: grant_id,
            model: model.to_string(),
            draw_w,
            deadline: end,
            hard_end: end,
            host_group: host_group.to_string(),
            adaptive_tts,
            tts_tier: tier,
            io_host_group: io_host_group.to_string(),
        };
        state.voice = Some(grant.clone());
        (Some(grant), None)
    }

    #[allow(clippy::too_many_arguments)]
    pub fn start_voice(
        &self,
        model: &str,
        seconds: u32,
        policy: &Policy,
        available_w: Option<f64>,
        host_group: &str,
        adaptive_tts: bool,
        io_host_group: &str,
    ) -> (Option<VoiceGrant>, Option<&'static str>) {
        self.start_voice_at(
            model,
            seconds,
            policy,
            available_w,
            host_group,
            adaptive_tts,
            io_host_group,
            mono_now(),
        )
    }

    fn voice_grant_at(&self, grant_id: &str, now: f64) -> Option<VoiceGrant> {
        let mut state = self.state.lock().unwrap();
        state.live_voice_at(now);
        state
            .voice
            .as_ref()
            .filter(|grant| grant.id == grant_id)
            .cloned()
    }

    pub fn voice_grant(&self, grant_id: &str) -> Option<VoiceGrant> {
        self.voice_grant_at(grant_id, mono_now())
    }

    #[allow(clippy::too_many_arguments)]
    fn renew_voice_at(
        &self,
        grant_id: &str,
        seconds: u32,
        policy: &Policy,
        available_w: Option<f64>,
        now: f64,
    ) -> (Option<VoiceGrant>, Option<&'static str>) {
        let mut state = self.state.lock().unwrap();
        state.live_voice_at(now);
        let Some(grant) = state.voice.clone() else {
            return (None, Some("expired"));
        };
        if grant.id != grant_id {
            return (None, Some("expired"));
        }
        let Some((tier, draw_w)) =
            Self::voice_allocation(&state, policy, available_w, grant.adaptive_tts)
        else {
            state.voice = None;
            return (None, Some("power"));
        };
        let updated = VoiceGrant {
            draw_w,
            tts_tier: tier,
            deadline: grant.hard_end.min(now + f64::from(seconds)),
            ..grant
        };
        state.voice = Some(updated.clone());
        (Some(updated), None)
    }

    pub fn renew_voice(
        &self,
        grant_id: &str,
        seconds: u32,
        policy: &Policy,
        available_w: Option<f64>,
    ) -> (Option<VoiceGrant>, Option<&'static str>) {
        self.renew_voice_at(grant_id, seconds, policy, available_w, mono_now())
    }

    fn end_voice_at(&self, grant_id: &str, now: f64) -> bool {
        let mut state = self.state.lock().unwrap();
        state.live_voice_at(now);
        let matches = state
            .voice
            .as_ref()
            .is_some_and(|grant| grant.id == grant_id);
        if !matches {
            return false;
        }
        state.voice = None;
        true
    }

    pub fn end_voice(&self, grant_id: &str) -> bool {
        self.end_voice_at(grant_id, mono_now())
    }

    fn snapshot_at(&self, now: f64) -> (HashMap<String, usize>, bool) {
        let mut state = self.state.lock().unwrap();
        let voice_busy = state.live_voice_at(now);
        let occupied = state
            .active
            .iter()
            .map(|(base, backend)| (base.clone(), backend.draws.len()))
            .collect();
        (occupied, voice_busy)
    }

    pub fn snapshot(&self) -> (HashMap<String, usize>, bool) {
        self.snapshot_at(mono_now())
    }

    pub fn active_voice_io_group(&self) -> String {
        let mut state = self.state.lock().unwrap();
        state.live_voice_at(mono_now());
        state
            .voice
            .as_ref()
            .map(|grant| grant.io_host_group.clone())
            .unwrap_or_default()
    }

    pub fn image_busy_groups(&self) -> HashSet<String> {
        let state = self.state.lock().unwrap();
        state
            .active
            .values()
            .filter(|backend| backend.image)
            .map(|backend| backend.host_group.clone())
            .collect()
    }

    /// Decrement one reserved draw for a backend base; used by the proxy.
    pub fn release_backend(&self, base: &str, draw_w: f64) {
        let mut state = self.state.lock().unwrap();
        if let Some(backend) = state.active.get_mut(base) {
            if let Some(index) = backend.draws.iter().position(|value| *value == draw_w) {
                backend.draws.remove(index);
            } else if let Some(index) = backend.draws.iter().rposition(|_| true) {
                backend.draws.remove(index);
            }
            if backend.draws.is_empty() {
                state.active.remove(base);
            }
        }
    }

    pub fn release(&self, base: &str, draw_w: f64) {
        self.release_backend(base, draw_w);
    }

    /// Reserve one eligible backend slot via the fleet scheduler.
    #[allow(clippy::too_many_arguments)]
    pub fn acquire(
        &self,
        candidates: &[Route],
        settings: &GateConfig,
        circuits: &Circuits,
        available_w: Option<f64>,
        single: bool,
        attempt: Option<u64>,
        ordered: bool,
        latencies: Option<&LatencyTracker>,
        warm: Option<&HashMap<String, bool>>,
    ) -> (Option<Route>, Option<(&'static str, u32)>) {
        if candidates.is_empty() {
            return (None, None);
        }
        let mut state = self.state.lock().unwrap();
        let now = mono_now();
        let voice = {
            state.live_voice_at(now);
            state.voice.clone()
        };
        let reserved = state.board_draw() + voice.as_ref().map_or(0.0, |grant| grant.draw_w);
        let metered = available_w.is_some();
        let (available_q, reserved_q) = if metered {
            let available = available_w.unwrap_or(0.0);
            if available < 0.0 {
                (
                    0i64,
                    ((reserved * 4.0).ceil() as i64 + 1).max(1),
                )
            } else {
                (
                    (available * 4.0).floor() as i64,
                    (reserved * 4.0).ceil() as i64,
                )
            }
        } else {
            (0, 0)
        };
        let is_image = candidates[0]
            .channel
            .as_ref()
            .is_some_and(|channel| channel.capability == "image");
        let request = DispatchRequest {
            is_image,
            metered,
            single,
            available_w: available_q,
            reserved_w: reserved_q,
            any_active: !state.active.is_empty() || voice.is_some(),
            ordered,
        };
        let mut host_ids: HashMap<String, i32> = HashMap::new();
        let mut workers = Vec::new();
        let mut circuit_waits: HashMap<i32, u32> = HashMap::new();
        for (index, candidate) in candidates.iter().enumerate() {
            let Some(channel) = candidate.channel.as_ref() else {
                continue;
            };
            let host_group = channel.physical_group();
            let next_id = host_ids.len() as i32;
            let host_id = *host_ids.entry(host_group.clone()).or_insert(next_id);
            let draws: Vec<f64> = state
                .active
                .get(&channel.base)
                .map(|backend| backend.draws.clone())
                .unwrap_or_default();
            let limit = settings.max_inflight(channel) as i32;
            let current_max = draws.iter().copied().fold(0.0_f64, f64::max);
            let additional = (channel.draw_w - current_max).max(0.0);
            let host_image_busy = state.image_busy(&host_group);
            let host_any_busy = voice
                .as_ref()
                .is_some_and(|grant| grant.host_group == host_group)
                || state
                    .active
                    .values()
                    .any(|backend| backend.host_group == host_group);
            let host_voice_yield = voice.as_ref().is_some_and(|grant| {
                !grant.io_host_group.is_empty() && grant.io_host_group == host_group
            });
            let wait = circuits.wait_seconds(&channel.name, now);
            if wait > 0 {
                circuit_waits.insert(index as i32, wait);
            }
            let latency_bucket = latencies
                .map(|tracker| tracker.bucket(&channel.name, Some(now)))
                .unwrap_or(0);
            workers.push(Worker {
                id: index as i32,
                host_group: host_id,
                capability_ok: true,
                online: wait == 0,
                active_slots: draws.len() as i32,
                max_slots: limit,
                draw_w: quarter_watts(Some(channel.draw_w)),
                additional_w: (additional * 4.0).ceil() as i32,
                on_demand: channel.on_demand(),
                backend_running: match warm.and_then(|warm| warm.get(&channel.base)) {
                    Some(value) => *value,
                    None => !channel.on_demand() || !draws.is_empty(),
                },
                host_image_busy,
                host_voice_yield,
                host_any_busy,
                quality_rank: candidate.quality_rank.unwrap_or(index as i32),
                latency_bucket,
            });
        }
        let mut remaining = workers.clone();
        while let Some(chosen) = select(&request, &remaining) {
            let worker_id = remaining[chosen].id;
            let candidate = &candidates[worker_id as usize];
            let Some(channel) = candidate.channel.as_ref() else {
                break;
            };
            let wait = circuits.blocked(&channel.name, attempt, mono_now());
            if wait == 0 {
                let entry = state
                    .active
                    .entry(channel.base.clone())
                    .or_insert_with(|| ActiveBackend {
                        host_group: channel.physical_group(),
                        image: channel.capability == "image",
                        draws: Vec::new(),
                    });
                entry.draws.push(channel.draw_w);
                let score_text = worker_score(&request, &remaining[chosen])
                    .iter()
                    .map(i64::to_string)
                    .collect::<Vec<_>>()
                    .join(",");
                state.scores.insert(channel.base.clone(), score_text);
                return (Some(candidate.clone()), None);
            }
            circuit_waits.insert(worker_id, wait);
            remaining = remaining
                .into_iter()
                .map(|item| {
                    if item.id == worker_id {
                        Worker {
                            online: false,
                            ..item
                        }
                    } else {
                        item
                    }
                })
                .collect();
        }
        let mut resource_failure: Option<(&'static str, u32)> = None;
        let mut circuit_failure: Option<(&'static str, u32)> = None;
        for worker in &remaining {
            match rejection_reason(&request, worker) {
                "busy" | "power" => {
                    resource_failure = Some((rejection_reason(&request, worker), 5))
                }
                "circuit" if circuit_failure.is_none() => {
                    circuit_failure = Some((
                        "circuit",
                        circuit_waits.get(&worker.id).copied().unwrap_or(5),
                    ))
                }
                _ => {}
            }
        }
        (None, resource_failure.or(circuit_failure))
    }

    /// Classify the exact physical blocker when `acquire` returned `busy`.
    pub fn busy_blocker(
        &self,
        candidates: &[Route],
        settings: &GateConfig,
        single: bool,
    ) -> (&'static str, Option<String>) {
        let mut state = self.state.lock().unwrap();
        let now = mono_now();
        state.live_voice_at(now);
        let voice = state.voice.clone();
        let is_image = candidates
            .first()
            .and_then(|route| route.channel.as_ref())
            .is_some_and(|channel| channel.capability == "image");
        let any_active = !state.active.is_empty() || voice.is_some();
        let grant_prefix = voice
            .as_ref()
            .map(|grant| grant.id.chars().take(8).collect::<String>());
        let mut blocker: Option<(&'static str, Option<String>)> = None;
        for candidate in candidates {
            let Some(channel) = candidate.channel.as_ref() else {
                continue;
            };
            let host_group = channel.physical_group();
            let active_slots = state
                .active
                .get(&channel.base)
                .map_or(0, |backend| backend.draws.len());
            let limit = settings.max_inflight(channel) as usize;
            if state.image_busy(&host_group) {
                blocker.get_or_insert(("image_exclusive", None));
                continue;
            }
            if is_image {
                let host_inflight = state
                    .active
                    .values()
                    .any(|backend| backend.host_group == host_group);
                if host_inflight {
                    blocker = Some(("host_inflight", None));
                    continue;
                }
                if voice
                    .as_ref()
                    .is_some_and(|grant| grant.host_group == host_group)
                {
                    blocker.get_or_insert(("voice_lease", grant_prefix.clone()));
                    continue;
                }
            } else if voice.as_ref().is_some_and(|grant| {
                !grant.io_host_group.is_empty() && grant.io_host_group == host_group
            }) {
                blocker.get_or_insert(("voice_yield", grant_prefix.clone()));
                continue;
            }
            if limit > 0 && active_slots >= limit {
                blocker = Some(("slot_full", None));
                continue;
            }
            if single && any_active {
                blocker.get_or_insert((
                    "single_slot",
                    if state.active.is_empty() {
                        grant_prefix.clone()
                    } else {
                        None
                    },
                ));
            }
        }
        blocker.unwrap_or(("slot_full", None))
    }

    pub fn last_score(&self, base: &str) -> Option<String> {
        let state = self.state.lock().unwrap();
        state.scores.get(base).cloned()
    }
}

/// Default fixed host group identifier used by Python settings.
pub fn local_host_group() -> &'static str {
    LOCAL_HOST_GROUP
}

#[cfg(test)]
mod tests {
    use super::*;

    const HOST: &str = "local";

    #[test]
    fn token_is_urlsafe_and_unique() {
        let first = token_urlsafe(16).unwrap();
        let second = token_urlsafe(16).unwrap();
        assert_eq!(first.len(), 22);
        assert_ne!(first, second);
        assert!(first
            .chars()
            .all(|ch| ch.is_ascii_alphanumeric() || ch == '-' || ch == '_'));
    }

    #[test]
    fn token_fails_closed_when_entropy_source_unreadable() {
        assert!(token_urlsafe_from_path("/nonexistent/fluxibri-csprng", 16).is_err());
    }

    #[test]
    fn start_voice_grants_until_end_or_expiry() {
        let reservations = Reservations::new();
        let policy = Policy::default();
        let (grant, blocked) = reservations.start_voice_at(
            "chain",
            60,
            &policy,
            Some(500.0),
            HOST,
            false,
            "pi.local",
            10.0,
        );
        assert_eq!(blocked, None);
        let grant = grant.unwrap();
        assert_eq!(grant.model, "chain");
        assert_eq!(grant.draw_w, 20.0);
        assert_eq!(grant.tts_tier, "standard");
        assert_eq!(grant.seconds_left_at(10.0), 60);
        assert_eq!(grant.seconds_left_at(40.5), 29);
        assert_eq!(grant.seconds_left_at(80.0), 0);
        assert_eq!(
            reservations.voice_status_at(20.0, 500.0, HOST, 20.0),
            (true, true, false)
        );
        let (_, blocked) =
            reservations.start_voice_at("chain", 60, &policy, Some(500.0), HOST, false, "", 20.0);
        assert_eq!(blocked, Some("busy"));
        assert_eq!(
            reservations.voice_grant_at(&grant.id, 20.0).unwrap().id,
            grant.id
        );
        assert_eq!(reservations.active_voice_io_group(), "pi.local");
        assert!(reservations.end_voice_at(&grant.id, 30.0));
        assert!(!reservations.end_voice_at(&grant.id, 30.0));
        assert!(reservations.voice_grant_at(&grant.id, 30.0).is_none());

        let (grant, _) =
            reservations.start_voice_at("chain", 10, &policy, Some(500.0), HOST, false, "", 100.0);
        let grant = grant.unwrap();
        assert!(reservations.voice_grant_at(&grant.id, 111.0).is_none());
        assert!(!reservations.end_voice_at(&grant.id, 111.0));
    }

    #[test]
    fn voice_requires_power_and_image_exclusivity() {
        let reservations = Reservations::new();
        let policy = Policy::default();
        let (grant, blocked) =
            reservations.start_voice_at("chain", 60, &policy, Some(10.0), HOST, false, "", 10.0);
        assert!(grant.is_none());
        assert_eq!(blocked, Some("power"));

        reservations.state.lock().unwrap().active.insert(
            "http://127.0.0.1:8090/v1".into(),
            ActiveBackend {
                host_group: HOST.into(),
                image: true,
                draws: vec![35.0],
            },
        );
        assert_eq!(reservations.image_busy_groups().len(), 1);
        assert_eq!(
            reservations.voice_status_at(20.0, 500.0, HOST, 10.0),
            (false, true, true)
        );
        let (_, blocked) =
            reservations.start_voice_at("chain", 60, &policy, Some(500.0), HOST, false, "", 10.0);
        assert_eq!(blocked, Some("image"));
    }

    #[test]
    fn adaptive_voice_tiers_and_reservation_headroom() {
        let policy = Policy {
            voice_quality_draw_w: 45.0,
            voice_quality_min_surplus_w: 400.0,
            ..Policy::default()
        };
        let reservations = Reservations::new();
        let (grant, _) =
            reservations.start_voice_at("chain", 60, &policy, Some(450.0), HOST, true, "", 10.0);
        let grant = grant.unwrap();
        assert_eq!(grant.tts_tier, "quality");
        assert_eq!(grant.draw_w, 45.0);
        reservations.end_voice_at(&grant.id, 10.0);

        let (grant, _) =
            reservations.start_voice_at("chain", 60, &policy, Some(300.0), HOST, true, "", 10.0);
        let grant = grant.unwrap();
        assert_eq!(grant.tts_tier, "economy");
        assert_eq!(grant.draw_w, 20.0);

        reservations.state.lock().unwrap().active.insert(
            "busy".into(),
            ActiveBackend {
                host_group: HOST.into(),
                image: false,
                draws: vec![35.0],
            },
        );
        // Existing reservations reduce the remaining surplus for renewal.
        let (renewed, blocked) =
            reservations.renew_voice_at(&grant.id, 60, &policy, Some(50.0), 20.0);
        assert!(renewed.is_none());
        assert_eq!(blocked, Some("power"));
        assert!(reservations.voice_grant_at(&grant.id, 20.0).is_none());
        reservations.release_backend("busy", 35.0);
        assert!(reservations.snapshot().0.is_empty());
    }

    #[test]
    fn renewal_extends_deadline_without_exceeding_hard_end() {
        let reservations = Reservations::new();
        let policy = Policy::default();
        let (grant, _) =
            reservations.start_voice_at("chain", 60, &policy, Some(500.0), HOST, false, "", 10.0);
        let grant = grant.unwrap();
        let (renewed, blocked) =
            reservations.renew_voice_at(&grant.id, 30, &policy, Some(500.0), 20.0);
        assert_eq!(blocked, None);
        let renewed = renewed.unwrap();
        assert_eq!(renewed.deadline, 50.0);
        assert_eq!(renewed.hard_end, 70.0);
        let (renewed, blocked) =
            reservations.renew_voice_at(&grant.id, 60, &policy, Some(500.0), 30.0);
        assert_eq!(blocked, None);
        assert_eq!(renewed.unwrap().deadline, 70.0);
        assert_eq!(
            reservations.renew_voice_at("missing", 60, &policy, Some(500.0), 30.0),
            (None, Some("expired"))
        );
    }

    #[test]
    fn busy_blocker_classifies_unlimited_channel_as_single_slot_not_slot_full() {
        let reservations = Reservations::new();
        let channels = serde_json::json!({
            "text": {
                "base": "http://127.0.0.1:8090/v1",
                "capability": "text",
                "models": ["m"],
                "draw_w": 20.0
            }
        })
        .to_string();
        let settings = crate::config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels),
            ("MODEL_SMALL".into(), "text:m".into()),
            ("MODEL_LARGE".into(), "text:m".into()),
        ])
        .unwrap();
        let ch = settings.channels["text"].clone();
        assert_eq!(settings.max_inflight(&ch), 0);
        // Simulate another active request on a different backend while `single = true`.
        reservations.state.lock().unwrap().active.insert(
            "http://127.0.0.1:8095/v1".into(),
            ActiveBackend {
                host_group: "other".into(),
                image: false,
                draws: vec![20.0],
            },
        );
        let candidate = crate::routing::Route {
            channel: Some(ch),
            ..Default::default()
        };
        let (blocker, _) = reservations.busy_blocker(&[candidate], &settings, true);
        assert_eq!(blocker, "single_slot");
    }
}
