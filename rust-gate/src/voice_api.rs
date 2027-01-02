//! Voice session lease endpoints (`/v1/session`, `/v1/session/renew`,
//! `/v1/session/end`, `/v1/session/{grant_id}`) and lease refusal helpers.

use crate::http_util::{
    attach_trace_header, bool_text, bypass_matches, collect_signals, decision_refusal, gate_log,
    grant_field, parse_body, payload_string, request_id, request_trace_id, response_with,
    send_json,
};
use crate::AppState;
use actix_web::{web, HttpRequest, HttpResponse};
use fluxibri_gate::policy::{surplus_w, Decision};
use serde_json::{json, Value};

pub(crate) const VOICE_POWER_BUSY: &str =
    "not enough surplus for voice alongside active model requests";
pub(crate) const VOICE_IMAGE_BUSY: &str = "a local image render is in progress";

fn expired_session(id: &str, grant_id: &str) -> HttpResponse {
    gate_log(
        "gate.session",
        &[
            ("id".into(), id.to_string()),
            ("action".into(), "renew".into()),
            ("grant".into(), grant_field(grant_id)),
            ("allowed".into(), "false".into()),
            ("reason".into(), "grant expired or unknown".into()),
            ("retry_after_s".into(), "30".into()),
        ],
    );
    send_json(
        id,
        410,
        json!({
            "error": {
                "type": "session",
                "message": "grant expired or unknown; the voice session must end with a spoken goodbye, then ask again",
            }
        }),
    )
}

fn revoked_session(id: &str, decision: &Decision, error: &str) -> HttpResponse {
    gate_log(
        "gate.session",
        &[
            ("id".into(), id.to_string()),
            ("action".into(), "renew".into()),
            ("grant".into(), grant_field("-")),
            ("allowed".into(), "false".into()),
            ("surplus_w".into(), format!("{:.1}", decision.surplus_w)),
            ("reason".into(), format!("revoked: {}", decision.reason)),
            ("retry_after_s".into(), decision.retry_after_s.to_string()),
        ],
    );
    let mut power = serde_json::to_value(decision).unwrap_or_else(|_| json!({}));
    if let Some(object) = power.as_object_mut() {
        object.insert("error".into(), Value::String(error.to_string()));
    }
    send_json(
        id,
        410,
        json!({
            "error": {
                "type": "session",
                "message": format!("revoked: {}", decision.reason),
            },
            "power": power,
        }),
    )
}

fn no_voice_channel(id: &str, channel: Option<&str>) -> HttpResponse {
    let mut fields = vec![
        ("id".into(), id.to_string()),
        ("action".into(), "start".into()),
        ("capability".into(), "voice".into()),
    ];
    if let Some(name) = channel {
        fields.push(("channel".into(), name.to_string()));
    }
    fields.push(("allowed".into(), "false".into()));
    fields.push(("reason".into(), "no voice channel configured".into()));
    fields.push(("retry_after_s".into(), "3600".into()));
    gate_log("gate.session", &fields);
    response_with(
        id,
        HttpResponse::build(actix_web::http::StatusCode::SERVICE_UNAVAILABLE),
        json!({"error": {"type": "session", "message": "no voice channel configured"}}),
        &[("Retry-After", "3600".to_string())],
    )
}

pub(crate) async fn session_start(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let trace = request_trace_id(&req);
    attach_trace_header(session_start_inner(req, data, body).await, trace.as_deref())
}

async fn session_start_inner(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let id = request_id(&req);
    let payload = parse_body(&body);
    let object = payload.as_ref().and_then(Value::as_object);
    let capability = match object.and_then(|map| map.get("capability")) {
        None => "voice".to_string(),
        Some(Value::String(value)) => value.clone(),
        Some(value) => value.to_string(),
    };
    if capability != "voice" {
        gate_log(
            "gate.session",
            &[
                ("id".into(), id.clone()),
                ("action".into(), "start".into()),
                ("capability".into(), capability.clone()),
                ("allowed".into(), "false".into()),
                ("reason".into(), "only voice needs a session".into()),
            ],
        );
        return send_json(
            &id,
            400,
            json!({
                "error": {
                    "type": "session",
                    "message": format!("only voice needs a session; {capability} is gated per request"),
                }
            }),
        );
    }
    let adaptive_tts = match object.and_then(|map| map.get("adaptive_tts")) {
        None => false,
        Some(Value::Bool(value)) => *value,
        Some(_) => {
            return send_json(
                &id,
                400,
                json!({
                    "error": {
                        "type": "session",
                        "message": "adaptive_tts must be a boolean",
                    }
                }),
            )
        }
    };
    let config = &data.config;
    let Some(channel) = config.channel_for_capability("voice") else {
        return no_voice_channel(&id, None);
    };
    if config.voice_model.is_empty() {
        return no_voice_channel(&id, Some(&channel.name));
    }
    let policy = &config.policy;
    let bypass = bypass_matches(&req, config);
    let mut available: Option<f64> = None;
    let seconds = if !bypass {
        let reading = collect_signals(&data).await;
        let signals = &reading.signals;
        let mut verdict = policy.decide_voice(signals, &config.voice_model);
        verdict = policy.with_signal_freshness(&verdict, reading.stale);
        if !verdict.allowed {
            gate_log(
                "gate.session",
                &[
                    ("id".into(), id.clone()),
                    ("action".into(), "start".into()),
                    ("capability".into(), "voice".into()),
                    ("channel".into(), channel.name.clone()),
                    ("model".into(), config.voice_model.clone()),
                    ("allowed".into(), "false".into()),
                    ("surplus_w".into(), format!("{:.1}", verdict.surplus_w)),
                    ("reason".into(), verdict.reason.clone()),
                    ("retry_after_s".into(), verdict.retry_after_s.to_string()),
                ],
            );
            return decision_refusal(&id, &verdict, &reading.error);
        }
        let seconds = verdict.seconds;
        available = Some(surplus_w(signals, policy));
        seconds
    } else {
        policy.voice_max_minutes * 60
    };
    let (grant, blocked) = data.reservations.start_voice(
        &config.voice_model,
        seconds,
        policy,
        available,
        &channel.physical_group(),
        adaptive_tts,
        &channel.io_host_group(),
    );
    if blocked == Some("power") || blocked == Some("image") {
        let reason = if blocked == Some("image") {
            VOICE_IMAGE_BUSY
        } else {
            VOICE_POWER_BUSY
        };
        gate_log(
            "gate.session",
            &[
                ("id".into(), id.clone()),
                ("action".into(), "start".into()),
                ("capability".into(), "voice".into()),
                ("channel".into(), channel.name.clone()),
                ("model".into(), config.voice_model.clone()),
                ("allowed".into(), "false".into()),
                ("reason".into(), reason.to_string()),
                ("retry_after_s".into(), "5".into()),
            ],
        );
        return response_with(
            &id,
            HttpResponse::build(actix_web::http::StatusCode::SERVICE_UNAVAILABLE),
            json!({"error": {"type": "power_busy", "message": reason}}),
            &[
                ("Retry-After", "5".to_string()),
                ("X-Fluxibri-Error-Type", "power_busy".to_string()),
            ],
        );
    }
    if blocked == Some("busy") {
        gate_log(
            "gate.session",
            &[
                ("id".into(), id.clone()),
                ("action".into(), "start".into()),
                ("capability".into(), "voice".into()),
                ("channel".into(), channel.name.clone()),
                ("model".into(), config.voice_model.clone()),
                ("allowed".into(), "false".into()),
                ("reason".into(), "one voice session at a time".into()),
                ("retry_after_s".into(), "30".into()),
            ],
        );
        return response_with(
            &id,
            HttpResponse::build(actix_web::http::StatusCode::TOO_MANY_REQUESTS),
            json!({
                "error": {
                    "type": "session",
                    "message": "one voice session at a time; end the other first",
                }
            }),
            &[("Retry-After", "30".to_string())],
        );
    }
    let Some(grant) = grant else {
        return send_json(
            &id,
            503,
            json!({"error": {"type": "session", "message": "voice grant unavailable"}}),
        );
    };
    gate_log(
        "gate.session",
        &[
            ("id".into(), id.clone()),
            ("action".into(), "start".into()),
            ("capability".into(), "voice".into()),
            ("grant".into(), grant_field(&grant.id)),
            ("channel".into(), channel.name.clone()),
            ("model".into(), config.voice_model.clone()),
            ("allowed".into(), "true".into()),
            ("seconds".into(), grant.seconds_left().to_string()),
            ("bypass".into(), bool_text(bypass || config.mode == "off")),
            ("tts_tier".into(), grant.tts_tier.clone()),
            ("draw_w".into(), format!("{:.1}", grant.draw_w)),
        ],
    );
    let session_base = channel
        .session_base
        .clone()
        .filter(|base| !base.is_empty())
        .unwrap_or_else(|| channel.base.clone());
    send_json(
        &id,
        200,
        json!({
            "ok": true,
            "grant_id": grant.id,
            "capability": "voice",
            "model": config.voice_model,
            "base_url": channel.base,
            "session_base": session_base,
            "seconds_left": grant.seconds_left(),
            "tts_tier": grant.tts_tier,
        }),
    )
}

pub(crate) async fn session_renew(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let trace = request_trace_id(&req);
    attach_trace_header(session_renew_inner(req, data, body).await, trace.as_deref())
}

async fn session_renew_inner(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let id = request_id(&req);
    let payload = parse_body(&body);
    let grant_id = payload_string(&payload, "grant_id");
    let Some(mut grant) = data.reservations.voice_grant(&grant_id) else {
        return expired_session(&id, &grant_id);
    };
    let config = &data.config;
    let policy = &config.policy;
    let bypass = bypass_matches(&req, config);
    if bypass {
        let (renewed, _) =
            data.reservations
                .renew_voice(&grant_id, policy.voice_max_minutes * 60, policy, None);
        let Some(renewed) = renewed else {
            return expired_session(&id, &grant_id);
        };
        grant = renewed;
    } else {
        let reading = collect_signals(&data).await;
        let signals = &reading.signals;
        let mut decision = policy.decide_voice(signals, &grant.model);
        decision = policy.with_signal_freshness(&decision, reading.stale);
        if !decision.allowed {
            data.reservations.end_voice(&grant_id);
            return revoked_session(&id, &decision, &reading.error);
        }
        let renewed = data.reservations.renew_voice(
            &grant_id,
            decision.seconds,
            policy,
            Some(surplus_w(signals, policy)),
        );
        if renewed.1 == Some("power") {
            decision.allowed = false;
            decision.tier = "idle".into();
            decision.seconds = 0;
            decision.reason = VOICE_POWER_BUSY.to_string();
            decision.retry_after_s = 5;
            return revoked_session(&id, &decision, &reading.error);
        }
        let Some(renewed) = renewed.0 else {
            return expired_session(&id, &grant_id);
        };
        grant = renewed;
    }
    gate_log(
        "gate.session",
        &[
            ("id".into(), id.clone()),
            ("action".into(), "renew".into()),
            ("grant".into(), grant_field(&grant.id)),
            ("allowed".into(), "true".into()),
            ("seconds_left".into(), grant.seconds_left().to_string()),
            ("bypass".into(), bool_text(bypass || config.mode == "off")),
            ("tts_tier".into(), grant.tts_tier.clone()),
            ("draw_w".into(), format!("{:.1}", grant.draw_w)),
        ],
    );
    send_json(
        &id,
        200,
        json!({
            "ok": true,
            "seconds_left": grant.seconds_left(),
            "tts_tier": grant.tts_tier,
        }),
    )
}

pub(crate) async fn session_end(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let id = request_id(&req);
    let trace = request_trace_id(&req);
    let payload = parse_body(&body);
    let grant_id = payload_string(&payload, "grant_id");
    let released = data.reservations.end_voice(&grant_id);
    gate_log(
        "gate.session",
        &[
            ("id".into(), id.clone()),
            ("action".into(), "end".into()),
            ("grant".into(), grant_field(&grant_id)),
            ("released".into(), bool_text(released)),
        ],
    );
    attach_trace_header(
        send_json(&id, 200, json!({"ok": true, "released": released})),
        trace.as_deref(),
    )
}

pub(crate) async fn session_status(
    req: HttpRequest,
    data: web::Data<AppState>,
    grant_id: web::Path<String>,
) -> HttpResponse {
    let id = request_id(&req);
    let trace = request_trace_id(&req);
    let response = match data.reservations.voice_grant(&grant_id) {
        None => send_json(
            &id,
            410,
            json!({
                "error": {
                    "type": "grant",
                    "message": "no such grant or expired",
                }
            }),
        ),
        Some(grant) => send_json(
            &id,
            200,
            json!({
                "alive": true,
                "capability": "voice",
                "model": grant.model,
                "seconds_left": grant.seconds_left(),
                "tts_tier": grant.tts_tier,
            }),
        ),
    };
    attach_trace_header(response, trace.as_deref())
}

#[cfg(test)]
mod tests {
    use crate::configure;
    use crate::test_support::state;
    use actix_web::{web, App};
    use fluxibri_gate::config::{self, GateConfig};
    use serde_json::{json, Value};

    fn voice_config(extra: &[(&str, &str)]) -> GateConfig {
        let channels = r#"{"text":{"base":"http://127.0.0.1:1/v1","capability":"text"},"voice":{"base":"http://127.0.0.1:2","capability":"voice","session_base":"http://127.0.0.1:1/v1","draw_w":20}}"#;
        let mut pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), channels.to_string()),
            ("MODEL_SMALL".to_string(), "text:small".to_string()),
            ("MODEL_LARGE".to_string(), "text:large".to_string()),
            ("VOICE_ALIAS".to_string(), "voice:chain".to_string()),
        ];
        for (key, value) in extra {
            pairs.push((key.to_string(), value.to_string()));
        }
        config::config_from_pairs(&pairs).unwrap()
    }

    #[actix_web::test]
    async fn voice_session_http_lifecycle_grants_renews_and_releases() {
        use actix_web::{http::header, test};
        let data = web::Data::new(state(voice_config(&[])));
        let app = test::init_service(App::new().app_data(data.clone()).configure(configure)).await;

        let start = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/session")
                .insert_header(("X-Request-ID", "voice-test"))
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"capability":"voice"}"#)
                .to_request(),
        )
        .await;
        assert_eq!(start.status().as_u16(), 200);
        assert_eq!(
            start.headers().get("X-Fluxibri-Request").unwrap(),
            "voice-test"
        );
        let body: Value = test::read_body_json(start).await;
        assert_eq!(body["ok"], true);
        assert_eq!(body["capability"], "voice");
        assert_eq!(body["model"], "chain");
        assert_eq!(body["base_url"], "http://127.0.0.1:2");
        assert_eq!(body["session_base"], "http://127.0.0.1:1/v1");
        assert_eq!(body["tts_tier"], "standard");
        let seconds = body["seconds_left"].as_i64().unwrap();
        assert!((595..=600).contains(&seconds), "seconds_left was {seconds}");
        let grant = body["grant_id"].as_str().unwrap().to_string();

        let status = test::call_service(
            &app,
            test::TestRequest::get()
                .uri(&format!("/v1/session/{grant}"))
                .to_request(),
        )
        .await;
        assert_eq!(status.status().as_u16(), 200);
        let body: Value = test::read_body_json(status).await;
        assert_eq!(body["alive"], true);
        assert_eq!(body["model"], "chain");

        let second = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/session")
                .set_payload(r#"{"capability":"voice"}"#)
                .to_request(),
        )
        .await;
        assert_eq!(second.status().as_u16(), 429);
        assert_eq!(second.headers().get(header::RETRY_AFTER).unwrap(), "30");
        let body: Value = test::read_body_json(second).await;
        assert_eq!(
            body["error"]["message"],
            "one voice session at a time; end the other first"
        );

        let power =
            test::call_service(&app, test::TestRequest::get().uri("/power").to_request()).await;
        let power: Value = test::read_body_json(power).await;
        assert_eq!(power["voice"]["busy"], true);
        assert_eq!(power["voice"]["allowed"], true);

        let renew = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/session/renew")
                .set_payload(json!({"grant_id": grant}).to_string())
                .to_request(),
        )
        .await;
        assert_eq!(renew.status().as_u16(), 200);
        let body: Value = test::read_body_json(renew).await;
        assert_eq!(body["ok"], true);
        assert_eq!(body["tts_tier"], "standard");

        let end = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/session/end")
                .set_payload(json!({"grant_id": grant}).to_string())
                .to_request(),
        )
        .await;
        assert_eq!(end.status().as_u16(), 200);
        let body: Value = test::read_body_json(end).await;
        assert_eq!(body["released"], true);

        let status = test::call_service(
            &app,
            test::TestRequest::get()
                .uri(&format!("/v1/session/{grant}"))
                .to_request(),
        )
        .await;
        assert_eq!(status.status().as_u16(), 410);
        let body: Value = test::read_body_json(status).await;
        assert_eq!(body["error"]["type"], "grant");
    }

    #[actix_web::test]
    async fn voice_session_rejects_bad_requests_and_stale_power() {
        use actix_web::test;
        let data = web::Data::new(state(voice_config(&[])));
        let app = test::init_service(App::new().app_data(data).configure(configure)).await;
        for (payload, message) in [
            (
                r#"{"capability":"text"}"#,
                "only voice needs a session; text is gated per request",
            ),
            (
                r#"{"capability":"voice","adaptive_tts":"yes"}"#,
                "adaptive_tts must be a boolean",
            ),
        ] {
            let response = test::call_service(
                &app,
                test::TestRequest::post()
                    .uri("/v1/session")
                    .set_payload(payload)
                    .to_request(),
            )
            .await;
            assert_eq!(response.status().as_u16(), 400);
            let body: Value = test::read_body_json(response).await;
            assert_eq!(body["error"]["message"], message);
        }

        let stale = voice_config(&[
            ("POWERGATE_MODE", "on"),
            ("ENERGY_ENDPOINT", "http://127.0.0.1:1/energy"),
        ]);
        let data = web::Data::new(state(stale));
        let app = test::init_service(App::new().app_data(data).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/session")
                .set_payload(r#"{"capability":"voice"}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 503);
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Code").unwrap(),
            "stale_signal"
        );
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Type").unwrap(),
            "power"
        );
        let body: Value = test::read_body_json(response).await;
        assert_eq!(body["error"]["code"], "stale_signal");
        assert_eq!(body["power"]["reason"], "stale power signal");
        assert_eq!(body["power"]["allowed"], false);
    }
}
